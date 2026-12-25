package mediaserver

import (
	"aura/cache"
	"aura/config"
	"aura/database"
	"aura/logging"
	"aura/mediaserver/localimage"
	"aura/models"
	"aura/utils"
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// libraryImageLister is a media server that lists the images of a whole library
type libraryImageLister interface {
	// Calls each for every movie or show, and its seasons and episodes when asked for
	ListLibraryImages(ctx context.Context, section models.LibrarySection, seasons, episodes bool, each func(models.ListedImages)) logging.LogErrorInfo
}

// selectedImageReader is a media server whose library list only says when an item was updated, so its images are asked for
type selectedImageReader interface {
	GetSelectedImage(ctx context.Context, ratingKey, imageType string) (selected models.ServerImage, found bool, Err logging.LogErrorInfo)
}

// imageFileReader is a media server that gives the file of an image it shows, empty when it can't have been applied by aura
type imageFileReader interface {
	GetImageFile(ctx context.Context, ratingKey, imageType, imageID string) ([]byte, logging.LogErrorInfo)
}

// pictureComparer is a media server that tells from the IDs of two images whether they are the same picture
type pictureComparer interface {
	SamePicture(imageType, idA, idB string) bool
}

const (
	// How many requests are sent to each media server at once
	imageCheckWorkers = 4
	// How many images are checked before they're saved, so a run that stops halfway carries on from there
	imageCheckSaveEvery = 200
	// A media server that fails this many times in a row is left for the next run
	imageCheckMaxFailures = 5
	// The most images downloaded from MediUX in a run, to compare with the media servers' images
	imageCheckMaxDownloads = 200
)

// Set in tests
var (
	listSavedImages    = database.ListSavedImages
	getImageCheckQueue = database.GetAllDownloadQueueJobs
	imageCheckRunning  sync.Mutex
	imageCheckLoading  = func() bool {
		return CurrentLibraryProgress().Running || cache.LibraryStore.IsEmpty() || otherMediaServersLoading()
	}
	getSectionForImages  = librarySectionForImages
	newImageCheckArtwork = itemArtwork
)

// CheckForChangedImages compares the images on every media server with the ones saved after they were applied.
// An image without a saved ID gets the one the media server shows now.
func CheckForChangedImages(ctx context.Context) logging.LogErrorInfo {
	ctx, logAction := logging.AddSubActionToContext(ctx, "Checking for Changed Images", logging.LevelInfo)
	defer logAction.Complete()

	if !imageCheckRunning.TryLock() {
		logAction.SetOutcome("already running")
		return logging.LogErrorInfo{}
	}
	defer imageCheckRunning.Unlock()
	if !config.AppliesImages() {
		logAction.SetOutcome("skipped, Apply Images to Media Server is off")
		return logging.LogErrorInfo{}
	}
	if imageCheckLoading() {
		logAction.SetOutcome("skipped, the libraries are still loading")
		return logging.LogErrorInfo{}
	}

	started := time.Now()
	current := config.Current.Clone()
	removeImagesOfRemovedServers(ctx, current.MediaServers)

	downloads := &atomic.Int64{}
	outcomes := make([]string, len(current.MediaServers))
	// Every media server at once, so a slow one doesn't hold up the others
	var wg sync.WaitGroup
	for i, server := range current.MediaServers {
		if !server.Enabled {
			continue
		}
		// Only the main media server's own settings have its User ID
		if server.ID == current.MainMediaServer {
			server = current.MediaServer
		}
		wg.Go(func() {
			defer logging.RecoverPanic("Check for Changed Images")
			check := &imageCheck{server: server, isMain: server.ID == current.MainMediaServer, started: started, downloads: downloads}
			if outcome, Err := check.run(ctx); Err.Message != "" {
				logAction.AppendWarning(server.Name, Err.Message)
			} else if check.changed > 0 {
				outcomes[i] = outcome
			}
		})
	}
	wg.Wait()
	outcomes = slices.DeleteFunc(outcomes, func(outcome string) bool { return outcome == "" })
	if len(outcomes) == 0 {
		logAction.SetOutcome("no changed images")
	} else {
		logAction.SetOutcome(strings.Join(outcomes, "; "))
	}
	return logging.LogErrorInfo{}
}

// removeImagesOfRemovedServers removes the images saved for media servers that aren't in Settings anymore
func removeImagesOfRemovedServers(ctx context.Context, servers []config.Config_MediaServer) {
	saved, Err := database.ListAppliedImageServers(ctx)
	if Err.Message != "" || len(servers) == 0 {
		return
	}
	for _, id := range saved {
		if !slices.ContainsFunc(servers, func(server config.Config_MediaServer) bool { return server.ID == id }) {
			database.DeleteAppliedImagesOfServer(ctx, id)
		}
	}
}

// imageCheck checks the images on one media server
type imageCheck struct {
	server    config.Config_MediaServer
	isMain    bool
	started   time.Time
	client    MediaServerInterface
	downloads *atomic.Int64 // From MediUX, for every media server

	mu       sync.Mutex
	results  []database.CheckedImage // Not saved yet
	failures int                     // In a row
	lastErr  logging.LogErrorInfo
	titles   []string // The changed images found in this run

	checked, added, changed, back, sameWithNewID, unread, overlays int
}

// checkedSpot is one saved image and where it is on the media server
type checkedSpot struct {
	saved     database.SavedImage
	before    *database.AppliedImage // nil without a saved ID
	titleKey  string                 // The movie or show on the media server
	ratingKey string                 // The movie, show, season or episode
	updatedAt int64
}

func appliedImageKey(tmdbID, libraryTitle, edition string, image models.ImageFile) string {
	return tmdbID + "|" + libraryTitle + "|" + edition + "|" + models.ImageSpot(image)
}

func (c *imageCheck) run(ctx context.Context) (outcome string, Err logging.LogErrorInfo) {
	ctx, logAction := logging.AddSubActionToContext(ctx, fmt.Sprintf("Checking the Images on %s", c.server.Name), logging.LevelInfo)
	defer logAction.Complete()
	logAction.FailuresAsWarnings()
	// The requests and images of thousands of items aren't logged one by one
	quiet := logging.WithCurrentAction(ctx, nil)

	if c.client, Err = newOtherMediaServerClient(&c.server); Err.Message != "" {
		logAction.SetErrorFromInfo(Err)
		return "", Err
	}
	// What was saved is read before the images on the media server, so a download in between is noticed
	applied, Err := database.ListAppliedImages(ctx, c.server.ID)
	if Err.Message != "" {
		return "", Err
	}
	saved, Err := listSavedImages(ctx)
	if Err.Message != "" {
		return "", Err
	}
	libraries := c.spotsByLibrary(ctx, saved, applied)

	for _, library := range libraries {
		if c.stopped() {
			break
		}
		// The other libraries are still checked when one can't be
		if libraryErr := c.checkLibrary(quiet, library); libraryErr.Message != "" {
			Err = libraryErr
			logAction.AppendWarning(library.title, "Could not check every image: "+libraryErr.Message)
		}
	}
	if saveErr := c.save(quiet); saveErr.Message != "" && Err.Message == "" {
		Err = saveErr
	}

	for name, count := range map[string]int{"checked": c.checked, "saved_first_time": c.added, "changed": c.changed, "changed_back": c.back,
		"same_picture_with_new_id": c.sameWithNewID, "left_for_next_run": c.unread, "skipped_with_overlay": c.overlays} {
		if count > 0 {
			logAction.AppendResult(name, count)
		}
	}
	if len(c.titles) > 0 {
		logAction.AppendResult("changed_images", c.titles)
	}
	outcome = fmt.Sprintf("%s: %d of %d images changed", c.server.Name, c.changed, c.checked)
	logAction.SetOutcomef("%d of %d images changed", c.changed, c.checked)
	return outcome, Err
}

// libraryToCheck is the saved images in one library of the media server
type libraryToCheck struct {
	title string
	spots []*checkedSpot
}

// spotsByLibrary finds each saved image's movie or show on the media server, and forgets the images that aren't saved anymore
func (c *imageCheck) spotsByLibrary(ctx context.Context, saved []database.SavedImage, applied []database.AppliedImage) []*libraryToCheck {
	before := map[string]*database.AppliedImage{}
	for i, image := range applied {
		before[appliedImageKey(image.TMDB_ID, image.LibraryTitle, image.Edition, models.ImageFile{Type: image.ImageType, SeasonNumber: image.SeasonNumber, EpisodeNumber: image.EpisodeNumber})] = &applied[i]
	}

	type found struct {
		ratingKey, library string
		gone               bool
	}
	items := map[string]found{}
	store := cache.MediaServerLibraryStore(c.server.ID, c.isMain)
	libraries := []*libraryToCheck{}
	byTitle := map[string]*libraryToCheck{}
	wanted := map[string]bool{}
	unsaved := []database.AppliedImage{}
	for _, image := range saved {
		item := image.Item
		spotKey := appliedImageKey(item.TMDB_ID, item.LibraryTitle, item.Edition, image.Image)
		wanted[spotKey] = true
		if !models.MediaServerTakesImage(c.server.Type, image.Image.Type) || !imageHasPlace(image.Image) {
			continue
		}
		itemKey := item.TMDB_ID + "|" + item.LibraryTitle + "|" + item.Edition
		on, ok := items[itemKey]
		if !ok {
			names := []string{item.LibraryTitle}
			if !c.isMain {
				names = mappedLibraries(c.server, item.LibraryTitle)
			}
			if onServer, library, isFound := findInLibraryStore(store, names, item); isFound {
				on = found{ratingKey: onServer.RatingKey, library: library}
			} else {
				on.gone = !c.isMain && librariesLoaded(store, names)
			}
			items[itemKey] = on
		}
		if on.ratingKey == "" {
			// It can't be checked or applied again there anymore
			if image := before[spotKey]; on.gone && image != nil {
				unsaved = append(unsaved, *image)
			}
			continue
		}
		library := byTitle[on.library]
		if library == nil {
			library = &libraryToCheck{title: on.library}
			byTitle[on.library] = library
			libraries = append(libraries, library)
		}
		library.spots = append(library.spots, &checkedSpot{saved: image, before: before[spotKey], titleKey: on.ratingKey})
	}

	for key, image := range before {
		if !wanted[key] && c.started.Sub(time.Unix(image.SavedAt, 0)) > database.AppliedImagesGrace {
			unsaved = append(unsaved, *image)
		}
	}
	deleteAppliedImages(ctx, unsaved)
	return libraries
}

// librariesLoaded is whether the items of every library are loaded, so an item that isn't in them is gone
func librariesLoaded(store *cache.MediaServerLibraryCache, titles []string) bool {
	for _, title := range titles {
		if section, found := store.GetSectionByTitle(title); !found || len(section.MediaItems) == 0 {
			return false
		}
	}
	return true
}

// imageHasPlace is whether a season image has its season, and a titlecard its episode
func imageHasPlace(image models.ImageFile) bool {
	switch image.Type {
	case "season_poster", "season_backdrop":
		return image.SeasonNumber != nil
	case "titlecard":
		return image.SeasonNumber != nil && image.EpisodeNumber != nil
	}
	return models.IsKnownImageType(image.Type)
}

func (c *imageCheck) checkLibrary(ctx context.Context, library *libraryToCheck) logging.LogErrorInfo {
	if lister, ok := c.client.(libraryImageLister); ok {
		return c.checkListedLibrary(ctx, lister, library)
	}
	if reader, ok := c.client.(imageIDReader); ok {
		return c.checkItems(ctx, reader, library)
	}
	return logging.LogErrorInfo{}
}

// placeKey is a movie, show, season or episode on the media server
type placeKey struct {
	titleKey        string
	season, episode int
}

func placeOf(spot *checkedSpot) placeKey {
	key := placeKey{spot.titleKey, -1, -1}
	switch spot.saved.Image.Type {
	case "titlecard":
		key.episode = *spot.saved.Image.EpisodeNumber
		key.season = *spot.saved.Image.SeasonNumber
	case "season_poster", "season_backdrop":
		key.season = *spot.saved.Image.SeasonNumber
	}
	return key
}

// checkListedLibrary checks the images with the library's list, for Plex, Emby and Jellyfin
func (c *imageCheck) checkListedLibrary(ctx context.Context, lister libraryImageLister, library *libraryToCheck) logging.LogErrorInfo {
	section, Err := getSectionForImages(ctx, c, library.title)
	if Err.Message != "" {
		return Err
	}
	seasons, episodes := false, false
	places := map[placeKey][]*checkedSpot{}
	for _, spot := range library.spots {
		key := placeOf(spot)
		places[key] = append(places[key], spot)
		seasons = seasons || (key.season >= 0 && key.episode < 0)
		episodes = episodes || key.episode >= 0
	}

	selected, asksForIDs := c.client.(selectedImageReader)
	type toCheck struct {
		spot *checkedSpot
		id   string
	}
	work := []toCheck{}
	Err = lister.ListLibraryImages(ctx, section, seasons, episodes, func(listed models.ListedImages) {
		key := placeKey{listed.TitleKey, listed.SeasonNumber, listed.EpisodeNumber}
		spots := places[key]
		if len(spots) == 0 {
			return
		}
		delete(places, key)
		for _, spot := range spots {
			spot.ratingKey, spot.updatedAt = listed.RatingKey, listed.UpdatedAt
			// Kometa only adds overlays to posters and titlecards, the other images are still checked
			if listed.HasOverlay && listedImageType(spot.saved.Image.Type) == "poster" {
				c.skipOverlay(spot)
				continue
			}
			if asksForIDs {
				if spot.before != nil && listed.UpdatedAt > 0 && spot.before.ServerUpdatedAt == listed.UpdatedAt {
					c.count(func() { c.checked++ })
					continue
				}
				work = append(work, toCheck{spot: spot})
				continue
			}
			if id := listed.IDs[listedImageType(spot.saved.Image.Type)]; id != "" {
				work = append(work, toCheck{spot, id})
			}
		}
	})
	if Err.Message != "" {
		return Err
	}

	return c.each(ctx, len(work), func(i int) logging.LogErrorInfo {
		spot, image := work[i].spot, models.ServerImage{ID: work[i].id}
		if asksForIDs {
			var found bool
			var Err logging.LogErrorInfo
			if image, found, Err = selected.GetSelectedImage(ctx, spot.ratingKey, spot.saved.Image.Type); Err.Message != "" || !found {
				return Err
			}
		}
		c.compare(ctx, spot, image)
		return logging.LogErrorInfo{}
	})
}

// listedImageType is the type a season or episode's image has in the library's list
func listedImageType(imageType string) string {
	switch imageType {
	case "season_poster", "titlecard":
		return "poster"
	case "season_backdrop":
		return "backdrop"
	}
	return imageType
}

// checkItems checks the images one movie or show at a time, for Silo and Tofa
func (c *imageCheck) checkItems(ctx context.Context, reader imageIDReader, library *libraryToCheck) logging.LogErrorInfo {
	items := [][]*checkedSpot{}
	index := map[string]int{}
	for _, spot := range library.spots {
		i, ok := index[spot.titleKey]
		if !ok {
			i = len(items)
			index[spot.titleKey] = i
			items = append(items, nil)
		}
		items[i] = append(items[i], spot)
	}
	return c.each(ctx, len(items), func(i int) logging.LogErrorInfo {
		spots := items[i]
		images := []models.ImageFile{}
		for _, spot := range spots {
			images = append(images, spot.saved.Image)
		}
		item := models.MediaItem{RatingKey: spots[0].titleKey, Type: spots[0].saved.Item.Type, TMDB_ID: spots[0].saved.Item.TMDB_ID,
			LibraryTitle: library.title, Title: spots[0].saved.Item.Title, Year: spots[0].saved.Item.Year}
		ids, Err := reader.GetImageIDs(ctx, item, images)
		for _, spot := range spots {
			if image, ok := ids[models.ImageSpot(spot.saved.Image)]; ok {
				spot.ratingKey = spot.titleKey
				c.compare(ctx, spot, image)
			}
		}
		return Err
	})
}

// each runs check for every index, a few at once. It stops when the media server keeps failing.
func (c *imageCheck) each(ctx context.Context, count int, check func(i int) logging.LogErrorInfo) logging.LogErrorInfo {
	next := make(chan int, count)
	for i := range count {
		next <- i
	}
	close(next)
	var wg sync.WaitGroup
	for range min(imageCheckWorkers, count) {
		wg.Go(func() {
			defer logging.RecoverPanic("Check for Changed Images")
			for i := range next {
				if c.stopped() || ctx.Err() != nil {
					return
				}
				c.finished(check(i))
				c.saveSome(ctx)
			}
		})
	}
	wg.Wait()
	if c.stopped() {
		return c.lastErr
	}
	if ctx.Err() != nil {
		return logging.LogErrorInfo{Message: ctx.Err().Error()}
	}
	return logging.LogErrorInfo{}
}

func (c *imageCheck) count(change func()) {
	c.mu.Lock()
	defer c.mu.Unlock()
	change()
}

func (c *imageCheck) stopped() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.failures >= imageCheckMaxFailures
}

// finished counts a request that failed. An item the media server doesn't have anymore isn't a failure.
func (c *imageCheck) finished(Err logging.LogErrorInfo) {
	c.mu.Lock()
	defer c.mu.Unlock()
	switch {
	case c.failures >= imageCheckMaxFailures:
	case Err.Message == "" || isNotFound(Err):
		c.failures = 0
	default:
		c.failures++
		c.unread++
		c.lastErr = Err
	}
}

// skipOverlay leaves out an image with Kometa's overlay, as it isn't the one aura applied.
// Kometa adds its label after the image, so a run in between may have found it as changed.
func (c *imageCheck) skipOverlay(spot *checkedSpot) {
	c.count(func() {
		c.overlays++
		if spot.before == nil || spot.before.ChangedAt == 0 {
			return
		}
		after := *spot.before
		// Checked again once the overlay is gone, even when Plex says nothing was updated
		after.ChangedAt, after.ChangedTo, after.ServerUpdatedAt = 0, "", 0
		c.results = append(c.results, database.CheckedImage{AppliedImage: after, Before: *spot.before})
	})
}

// compare decides whether the image on the media server is the one saved
func (c *imageCheck) compare(ctx context.Context, spot *checkedSpot, image models.ServerImage) {
	item := spot.saved.Item
	if spot.before == nil {
		c.count(func() {
			c.checked++
			c.added++
			c.results = append(c.results, database.CheckedImage{New: true, AppliedImage: database.AppliedImage{
				TMDB_ID: item.TMDB_ID, LibraryTitle: item.LibraryTitle, Edition: item.Edition,
				ImageType: spot.saved.Image.Type, SeasonNumber: spot.saved.Image.SeasonNumber, EpisodeNumber: spot.saved.Image.EpisodeNumber,
				ServerID: c.server.ID, ImageID: spot.saved.Image.ID, ServerImageID: image.ID, PictureHash: image.PictureHash,
				ServerUpdatedAt: spot.updatedAt, SavedAt: time.Now().Unix(),
			}})
		})
		return
	}

	before := *spot.before
	after := before
	after.ServerUpdatedAt = spot.updatedAt
	switch {
	case image.ID == before.ServerImageID:
		after.ChangedAt, after.ChangedTo = 0, ""
	case before.ChangedAt > 0 && image.ID == before.ChangedTo:
		// Already found by an earlier run
	default:
		same, hash, known := c.samePicture(ctx, spot, image)
		if !known {
			c.count(func() { c.unread++ })
			return
		}
		if same {
			after.ServerImageID, after.ChangedAt, after.ChangedTo = image.ID, 0, ""
			if hash != "" {
				after.PictureHash = hash
			}
		} else {
			after.ChangedAt, after.ChangedTo = time.Now().Unix(), image.ID
		}
	}

	c.count(func() {
		c.checked++
		if after.ChangedAt > 0 {
			c.changed++
		}
		switch {
		case after.ChangedAt > 0 && after.ChangedTo != before.ChangedTo:
			c.titles = append(c.titles, fmt.Sprintf("%s: %s", utils.MediaItemInText(item), imageInText(spot.saved.Image)))
		case after.ChangedAt == 0 && before.ChangedAt > 0:
			c.back++
		case after.ServerImageID != before.ServerImageID:
			c.sameWithNewID++
		}
		if after != before {
			c.results = append(c.results, database.CheckedImage{AppliedImage: after, Before: before})
		}
	})
}

// imageInText is an image's type with its season and episode, like titlecard S01E02
func imageInText(image models.ImageFile) string {
	switch {
	case image.SeasonNumber != nil && image.EpisodeNumber != nil:
		return fmt.Sprintf("%s S%02dE%02d", image.Type, *image.SeasonNumber, *image.EpisodeNumber)
	case image.SeasonNumber != nil:
		return fmt.Sprintf("%s %d", image.Type, *image.SeasonNumber)
	}
	return image.Type
}

// samePicture is whether the image with a new ID is still the picture that was saved, like the copy aura saved next to your media.
// known is false when that couldn't be checked, so the next run tries again. hash is the picture's, when it's known.
func (c *imageCheck) samePicture(ctx context.Context, spot *checkedSpot, image models.ServerImage) (same bool, hash string, known bool) {
	imageType := spot.saved.Image.Type
	if comparer, ok := c.client.(pictureComparer); ok {
		return comparer.SamePicture(imageType, spot.before.ServerImageID, image.ID), "", true
	}
	hash = spot.before.PictureHash
	if hash != "" && hash == image.PictureHash {
		return true, hash, true
	}
	reader, ok := c.client.(imageFileReader)
	if !ok {
		return false, "", true
	}
	data, Err := reader.GetImageFile(ctx, spot.ratingKey, imageType, image.ID)
	if Err.Message != "" {
		return false, "", false
	}
	if len(data) == 0 {
		return false, "", true
	}
	shown := localimage.PictureHash(data)
	if hash != "" {
		return shown == hash, shown, true
	}

	// Without the picture's hash, only the image on MediUX can tell
	if spot.before.ImageID != spot.saved.Image.ID {
		return false, "", true
	}
	if c.downloads.Add(1) > imageCheckMaxDownloads {
		return false, "", false
	}
	source := newImageCheckArtwork(&spot.saved.Item, spot.saved.Image)
	if _, _, Err := source.Bytes(ctx, c.server.Type); Err.Message != "" {
		return false, "", false
	}
	return shown == source.UploadedHash(c.server.Type), shown, true
}

// saveSome saves the results once there are enough of them
func (c *imageCheck) saveSome(ctx context.Context) {
	c.mu.Lock()
	enough := len(c.results) >= imageCheckSaveEvery
	c.mu.Unlock()
	if enough {
		if Err := c.save(ctx); Err.Message != "" {
			c.count(func() { c.failures, c.lastErr = imageCheckMaxFailures, Err })
		}
	}
}

// save saves the results, without the items in the Download Queue as their images are about to change
func (c *imageCheck) save(ctx context.Context) logging.LogErrorInfo {
	c.mu.Lock()
	results := c.results
	c.results = nil
	c.mu.Unlock()
	if len(results) == 0 {
		return logging.LogErrorInfo{}
	}
	jobs, Err := getImageCheckQueue(ctx)
	if Err.Message != "" {
		return Err
	}
	queued := map[string]bool{}
	for _, job := range jobs {
		queued[job.TMDB_ID] = true
	}
	results = slices.DeleteFunc(results, func(result database.CheckedImage) bool { return queued[result.TMDB_ID] })
	return database.SaveCheckedImages(ctx, results)
}

// librarySectionForImages is the library on the media server. Right after a start the library cache doesn't have its ID yet, so the media server is asked.
func librarySectionForImages(ctx context.Context, c *imageCheck, title string) (models.LibrarySection, logging.LogErrorInfo) {
	if cached, found := cache.MediaServerLibraryStore(c.server.ID, c.isMain).GetSectionByTitle(title); found && cached.ID != "" && cached.Type != "" {
		return models.LibrarySection{LibrarySectionBase: cached.LibrarySectionBase}, logging.LogErrorInfo{}
	}
	section := models.LibrarySection{LibrarySectionBase: models.LibrarySectionBase{Title: title}}
	found, Err := c.client.GetLibrarySectionDetails(ctx, &section)
	if Err.Message == "" && !found {
		Err = logging.LogErrorInfo{Message: fmt.Sprintf("Library '%s' was not found on %s", title, c.server.Name)}
	}
	return section, Err
}
