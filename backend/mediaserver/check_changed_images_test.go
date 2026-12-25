package mediaserver

import (
	"aura/cache"
	"aura/config"
	"aura/database"
	"aura/logging"
	"aura/mediaserver/artwork"
	"aura/mediaserver/localimage"
	"aura/mediux"
	"aura/models"
	"context"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

// listedServer lists its images' IDs, like Jellyfin
type listedServer struct {
	fakeMediaServer
	images []models.ListedImages
	files  map[string]string // The file of each image, by its ID
	err    string
}

func (s *listedServer) ListLibraryImages(ctx context.Context, section models.LibrarySection, seasons, episodes bool, each func(models.ListedImages)) logging.LogErrorInfo {
	if s.err != "" {
		return logging.LogErrorInfo{Message: s.err}
	}
	for _, image := range s.images {
		each(image)
	}
	return logging.LogErrorInfo{}
}

func (s *listedServer) GetImageFile(ctx context.Context, ratingKey, imageType, imageID string) ([]byte, logging.LogErrorInfo) {
	file, ok := s.files[imageID]
	if !ok {
		return nil, logging.LogErrorInfo{Message: "no answer"}
	}
	return []byte(file), logging.LogErrorInfo{}
}

// updatedServer only lists when its items were updated, like Plex
type updatedServer struct {
	listedServer
	selected map[string]string // The ID of the selected image, by rating key
	asked    int
}

func (s *updatedServer) GetSelectedImage(ctx context.Context, ratingKey, imageType string) (models.ServerImage, bool, logging.LogErrorInfo) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.asked++
	id, ok := s.selected[ratingKey]
	return models.ServerImage{ID: id}, ok, logging.LogErrorInfo{}
}

// openImageCheckDB is an empty database in a temporary folder
func openImageCheckDB(t *testing.T) {
	t.Helper()
	t.Setenv(config.DatabasePathEnv, filepath.Join(t.TempDir(), "images.db"))
	previousDB := database.Client
	if _, Err := database.Init(context.Background()); Err.Message != "" {
		t.Fatal(Err.Message)
	}
	t.Cleanup(func() {
		database.Close(context.Background())
		database.Client = previousDB
	})
}

// setupImageCheck is a main media server with a movie and a show, and their saved images in an empty database
func setupImageCheck(t *testing.T, serverType string, client MediaServerInterface) (run func(t *testing.T) map[string]database.AppliedImage) {
	t.Helper()
	openImageCheckDB(t)
	previousConfig, previousClient, previousStore := config.Current, newOtherMediaServerClient, cache.LibraryStore
	previousSaved, previousQueue, previousLoading, previousArtwork := listSavedImages, getImageCheckQueue, imageCheckLoading, newImageCheckArtwork
	t.Cleanup(func() {
		config.Current, newOtherMediaServerClient, cache.LibraryStore = previousConfig, previousClient, previousStore
		listSavedImages, getImageCheckQueue, imageCheckLoading, newImageCheckArtwork = previousSaved, previousQueue, previousLoading, previousArtwork
	})

	cfg := config.DefaultConfig()
	cfg.MediaServers = []config.Config_MediaServer{{ID: "main", Name: serverType, Enabled: true, Type: serverType}}
	cfg.MainMediaServer = "main"
	cfg.LoadMainMediaServer()
	config.Current = cfg
	cache.LibraryStore = cache.Cache_NewLibraryCache()
	movie := models.MediaItem{TMDB_ID: "1", Type: "movie", RatingKey: "100", LibraryTitle: "Movies", Title: "Movie", Year: 2024}
	show := models.MediaItem{TMDB_ID: "2", Type: "show", RatingKey: "200", LibraryTitle: "Series", Title: "Show", Year: 2024}
	cache.LibraryStore.UpdateSection(&models.LibrarySection{LibrarySectionBase: models.LibrarySectionBase{ID: "1", Title: "Movies", Type: "movie"}, MediaItems: []models.MediaItem{movie}})
	cache.LibraryStore.UpdateSection(&models.LibrarySection{LibrarySectionBase: models.LibrarySectionBase{ID: "2", Title: "Series", Type: "show"}, MediaItems: []models.MediaItem{show}})

	one, two := 1, 2
	listSavedImages = func(context.Context) ([]database.SavedImage, logging.LogErrorInfo) {
		return []database.SavedImage{
			{Item: movie, Image: models.ImageFile{ID: "movie poster", Type: "poster"}},
			{Item: show, Image: models.ImageFile{ID: "season poster", Type: "season_poster", SeasonNumber: &one}},
			{Item: show, Image: models.ImageFile{ID: "titlecard", Type: "titlecard", SeasonNumber: &one, EpisodeNumber: &two}},
		}, logging.LogErrorInfo{}
	}
	getImageCheckQueue = func(context.Context) ([]database.DownloadQueueJob, logging.LogErrorInfo) {
		return nil, logging.LogErrorInfo{}
	}
	imageCheckLoading = func() bool { return false }
	// The file on MediUX is the image's ID
	newImageCheckArtwork = func(_ *models.MediaItem, file models.ImageFile) *artwork.Image {
		source := artwork.New(file)
		source.Fetch = func(context.Context, models.ImageFile, mediux.ImageQuality, string) (mediux.DownloadedImage, logging.LogErrorInfo) {
			return mediux.DownloadedImage{Data: []byte(file.ID), ContentType: "image/jpeg"}, logging.LogErrorInfo{}
		}
		return source
	}
	config.Current.MediaServer.UserID = "user"
	newOtherMediaServerClient = func(server *config.Config_MediaServer) (MediaServerInterface, logging.LogErrorInfo) {
		if server.ID == "main" && server.UserID != "user" {
			t.Error("the main media server is asked without its User ID")
		}
		return client, logging.LogErrorInfo{}
	}

	return func(t *testing.T) map[string]database.AppliedImage {
		t.Helper()
		ctx, ld := logging.CreateLoggingContext(context.Background(), "test")
		if Err := CheckForChangedImages(logging.WithCurrentAction(ctx, ld.AddAction("test", logging.LevelInfo))); Err.Message != "" {
			t.Fatal(Err.Message)
		}
		images, Err := database.ListAppliedImages(context.Background(), "main")
		if Err.Message != "" {
			t.Fatal(Err.Message)
		}
		byType := map[string]database.AppliedImage{}
		for _, image := range images {
			byType[image.ImageType] = image
		}
		return byType
	}
}

func listedMovie(id string) models.ListedImages {
	return models.ListedImages{TitleKey: "100", SeasonNumber: -1, EpisodeNumber: -1, RatingKey: "100", IDs: map[string]string{"poster": id}}
}

func TestCheckForChangedImages(t *testing.T) {
	server := &listedServer{images: []models.ListedImages{
		listedMovie("a"),
		{TitleKey: "200", SeasonNumber: 1, EpisodeNumber: -1, RatingKey: "201", IDs: map[string]string{"poster": "s"}},
		{TitleKey: "200", SeasonNumber: 1, EpisodeNumber: 2, RatingKey: "212", IDs: map[string]string{"poster": "e"}},
	}, files: map[string]string{}}
	run := setupImageCheck(t, "Jellyfin", server)

	// The first run saves what the server shows, and nothing counts as changed
	images := run(t)
	if len(images) != 3 || images["poster"].ServerImageID != "a" || images["season_poster"].ServerImageID != "s" || images["titlecard"].ServerImageID != "e" {
		t.Fatalf("images = %+v, want all three saved", images)
	}
	if poster := images["poster"]; poster.FromDownload || poster.ChangedAt != 0 || poster.ImageID != "movie poster" {
		t.Errorf("poster = %+v", poster)
	}

	// Each step is a run after the server shows another image
	for _, step := range []struct {
		name, id, file        string
		queued                bool
		wantID, wantChangedTo string
	}{
		{name: "same image", id: "a", wantID: "a"},
		{name: "picture that can't be read", id: "b", wantID: "a"},
		{name: "item in the Download Queue", id: "b", file: "another picture", queued: true, wantID: "a"},
		{name: "another picture", id: "b", file: "another picture", wantID: "a", wantChangedTo: "b"},
		{name: "still the other picture", id: "b", wantID: "a", wantChangedTo: "b"},
		{name: "back to the saved image", id: "a", wantID: "a"},
		{name: "same picture as on MediUX with a new ID", id: "c", file: "movie poster", wantID: "c"},
		{name: "the copy aura saved", id: "d", file: "movie poster\naura:20261224T093000.000000000Z:0a1b2c3d4e5f", wantID: "d"},
		{name: "an older copy aura saved", id: "f", file: "old poster\naura:20261124T093000.000000000Z:0a1b2c3d4e5f", wantID: "d", wantChangedTo: "f"},
		{name: "no image", id: "", wantID: "d", wantChangedTo: "f"},
	} {
		server.images[0] = listedMovie(step.id)
		if step.file != "" {
			server.files[step.id] = step.file
		}
		getImageCheckQueue = func(context.Context) ([]database.DownloadQueueJob, logging.LogErrorInfo) {
			if step.queued {
				return []database.DownloadQueueJob{{TMDB_ID: "1"}}, logging.LogErrorInfo{}
			}
			return nil, logging.LogErrorInfo{}
		}
		poster := run(t)["poster"]
		if poster.ServerImageID != step.wantID || poster.ChangedTo != step.wantChangedTo || (poster.ChangedAt > 0) != (step.wantChangedTo != "") {
			t.Errorf("%s: saved %s, changed to %q at %d, want %s and %q", step.name, poster.ServerImageID, poster.ChangedTo, poster.ChangedAt, step.wantID, step.wantChangedTo)
		}
		if step.queued {
			delete(server.files, step.id)
		}
	}

	// A server that's down changes nothing
	server.err = "down"
	if images := run(t); len(images) != 3 || images["poster"].ChangedTo != "f" {
		t.Errorf("images = %+v, want them kept while the server is down", images)
	}
	server.err = ""

	// The images of a set that was deleted go away, but not right after they were saved
	listSavedImages = func(context.Context) ([]database.SavedImage, logging.LogErrorInfo) {
		return nil, logging.LogErrorInfo{}
	}
	if images := run(t); len(images) != 3 {
		t.Errorf("%d images, want new ones kept for an hour", len(images))
	}
	old := images["poster"]
	old.SavedAt = time.Now().Add(-2 * time.Hour).Unix()
	if Err := database.SaveAppliedImages(context.Background(), []database.AppliedImage{old}); Err.Message != "" {
		t.Fatal(Err.Message)
	}
	if images := run(t); len(images) != 2 {
		t.Errorf("%d images, want the old one removed", len(images))
	}

	// A removed media server's images go away
	servers := config.Current.MediaServers
	config.Current.MediaServers = nil
	if images := run(t); len(images) != 2 {
		t.Errorf("%d images, want them kept without any media server in Settings", len(images))
	}
	config.Current.MediaServers = servers
	config.Current.MediaServers[0].ID = "new"
	if images := run(t); len(images) != 0 {
		t.Errorf("%d images left of a removed media server", len(images))
	}
}

func TestCheckForChangedImagesAsksOnlyForUpdatedItems(t *testing.T) {
	movie := models.ListedImages{TitleKey: "100", SeasonNumber: -1, EpisodeNumber: -1, RatingKey: "100", UpdatedAt: 10}
	server := &updatedServer{selected: map[string]string{"100": "upload://a"}}
	server.fakeMediaServer = fakeMediaServer{mu: &sync.Mutex{}}
	server.images = []models.ListedImages{movie}
	server.files = map[string]string{"metadata://b": "from Kometa"}
	run := setupImageCheck(t, "Plex", server)

	if poster := run(t)["poster"]; server.asked != 1 || poster.ServerImageID != "upload://a" || poster.ServerUpdatedAt != 10 {
		t.Fatalf("asked %d times, poster = %+v", server.asked, poster)
	}
	if run(t); server.asked != 1 {
		t.Errorf("asked %d times, want no request for an item that wasn't updated", server.asked)
	}

	// Kometa's overlay isn't a changed image
	server.selected["100"] = "metadata://b"
	server.images[0].UpdatedAt, server.images[0].HasOverlay = 20, true
	if poster := run(t)["poster"]; server.asked != 1 || poster.ChangedAt != 0 {
		t.Errorf("asked %d times, poster = %+v, want it skipped with an overlay", server.asked, poster)
	}
	server.images[0].HasOverlay = false
	if poster := run(t)["poster"]; server.asked != 2 || poster.ChangedTo != "metadata://b" || poster.ServerUpdatedAt != 20 {
		t.Errorf("asked %d times, poster = %+v, want it changed", server.asked, poster)
	}
}

func TestCheckForChangedImagesWithKometaOverlays(t *testing.T) {
	server := &updatedServer{selected: map[string]string{"100": "aura", "201": "season"}}
	server.fakeMediaServer = fakeMediaServer{mu: &sync.Mutex{}}
	server.files = map[string]string{"kometa": "with an overlay", "other": "another backdrop"}
	server.images = []models.ListedImages{
		{TitleKey: "100", SeasonNumber: -1, EpisodeNumber: -1, RatingKey: "100", UpdatedAt: 10},
		{TitleKey: "200", SeasonNumber: 1, EpisodeNumber: -1, RatingKey: "201", UpdatedAt: 10},
	}
	run := setupImageCheck(t, "Plex", server)
	saved, _ := listSavedImages(context.Background())
	saved = append(saved, database.SavedImage{Item: saved[0].Item, Image: models.ImageFile{ID: "movie backdrop", Type: "backdrop"}})
	listSavedImages = func(context.Context) ([]database.SavedImage, logging.LogErrorInfo) {
		return saved, logging.LogErrorInfo{}
	}
	run(t)

	// Kometa uploaded its poster, but hasn't added the label yet
	server.selected["100"], server.images[0].UpdatedAt = "kometa", 20
	if poster := run(t)["poster"]; poster.ChangedTo != "kometa" {
		t.Fatalf("poster = %+v, want it changed without the label", poster)
	}

	// With the label it isn't changed anymore. The backdrop is still checked.
	server.selected["100"], server.images[0].UpdatedAt, server.images[0].HasOverlay = "other", 30, true
	images := run(t)
	if poster := images["poster"]; poster.ChangedAt != 0 || poster.ChangedTo != "" || poster.ServerImageID != "aura" {
		t.Errorf("poster = %+v, want it no longer changed", poster)
	}
	if images["backdrop"].ChangedTo != "other" {
		t.Errorf("backdrop = %+v, want it changed", images["backdrop"])
	}
	if images["season_poster"].ChangedAt != 0 {
		t.Errorf("season poster = %+v, want it unchanged", images["season_poster"])
	}

	// Without the overlay it's checked again, even with the same updated time
	server.selected["100"], server.images[0].HasOverlay = "kometa", false
	if poster := run(t)["poster"]; poster.ChangedTo != "kometa" {
		t.Errorf("poster = %+v, want it checked again without the label", poster)
	}
}

// itemServer gives the IDs of one item at a time and compares them itself, like Silo
type itemServer struct {
	fakeMediaServer
	ids   map[string]string // By image type
	err   logging.LogErrorInfo
	asked int
}

func (s *itemServer) GetImageIDs(ctx context.Context, item models.MediaItem, images []models.ImageFile) (map[string]models.ServerImage, logging.LogErrorInfo) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.asked++
	ids := map[string]models.ServerImage{}
	for _, image := range images {
		if id := s.ids[image.Type]; id != "" {
			ids[models.ImageSpot(image)] = models.ServerImage{ID: id}
		}
	}
	return ids, s.err
}

func (s *itemServer) SamePicture(imageType, idA, idB string) bool { return idA[0] == idB[0] }

func TestCheckForChangedImagesOneItemAtATime(t *testing.T) {
	server := &itemServer{fakeMediaServer: fakeMediaServer{mu: &sync.Mutex{}}, ids: map[string]string{"poster": "a1", "season_poster": "s1", "titlecard": "t1"}}
	run := setupImageCheck(t, "Silo", server)
	if images := run(t); len(images) != 3 || server.asked != 2 {
		t.Fatalf("asked %d times, images = %+v, want one request for each item", server.asked, images)
	}
	server.ids = map[string]string{"poster": "a2", "season_poster": "x1"}
	images := run(t)
	if poster := images["poster"]; poster.ServerImageID != "a2" || poster.ChangedAt != 0 {
		t.Errorf("poster = %+v, want the new ID of the same picture", poster)
	}
	if season := images["season_poster"]; season.ServerImageID != "s1" || season.ChangedTo != "x1" {
		t.Errorf("season poster = %+v, want it changed", season)
	}
	if titlecard := images["titlecard"]; titlecard.ServerImageID != "t1" || titlecard.ChangedAt != 0 {
		t.Errorf("titlecard = %+v, want a missing one left alone", titlecard)
	}
}

func TestCheckForChangedImagesStopsWhenTheServerKeepsFailing(t *testing.T) {
	server := &itemServer{fakeMediaServer: fakeMediaServer{mu: &sync.Mutex{}}, err: logging.LogErrorInfo{Message: "down"}}
	run := setupImageCheck(t, "Silo", server)
	movies := &models.LibrarySection{LibrarySectionBase: models.LibrarySectionBase{ID: "1", Title: "Movies", Type: "movie"}}
	saved := []database.SavedImage{}
	for i := range 100 {
		movie := models.MediaItem{TMDB_ID: string(rune('0' + i)), Type: "movie", RatingKey: string(rune('0' + i)), LibraryTitle: "Movies"}
		movies.MediaItems = append(movies.MediaItems, movie)
		saved = append(saved, database.SavedImage{Item: movie, Image: models.ImageFile{ID: "p", Type: "poster"}})
	}
	cache.LibraryStore.UpdateSection(movies)
	listSavedImages = func(context.Context) ([]database.SavedImage, logging.LogErrorInfo) {
		return saved, logging.LogErrorInfo{}
	}
	if images := run(t); len(images) != 0 || server.asked >= 5+imageCheckWorkers {
		t.Errorf("asked %d times, want it to stop after %d", server.asked, imageCheckMaxFailures)
	}
	// Without an answer nothing was found, and items the server doesn't have don't count
	server.asked, server.err = 0, logging.LogErrorInfo{Message: "gone", Detail: map[string]any{"status_code": 404}}
	if run(t); server.asked != 100 {
		t.Errorf("asked %d times, want every item", server.asked)
	}
}

func TestCheckForChangedImagesOff(t *testing.T) {
	server := &listedServer{images: []models.ListedImages{listedMovie("a")}}
	run := setupImageCheck(t, "Jellyfin", server)
	config.Current.UserPreferences.ApplyImages = false
	config.Current.Images.SaveImagesLocally.Enabled = true
	if images := run(t); len(images) != 0 {
		t.Errorf("images = %+v, want none while images aren't applied", images)
	}
	config.Current.UserPreferences.ApplyImages = true
	otherMediaServersRunning.Store(true)
	loading := otherMediaServersLoading()
	otherMediaServersRunning.Store(false)
	if !loading || otherMediaServersLoading() {
		t.Error("the other media servers count as loading only while they load")
	}
	imageCheckLoading = func() bool { return true }
	if images := run(t); len(images) != 0 {
		t.Errorf("images = %+v, want none while the libraries load", images)
	}
}

func TestPictureHashMatchesUploadedHash(t *testing.T) {
	source := artwork.New(models.ImageFile{ID: "p", Type: "poster"})
	source.Fetch = func(context.Context, models.ImageFile, mediux.ImageQuality, string) (mediux.DownloadedImage, logging.LogErrorInfo) {
		return mediux.DownloadedImage{Data: []byte("picture"), ContentType: "image/jpeg"}, logging.LogErrorInfo{}
	}
	if _, _, Err := source.Bytes(context.Background(), "Plex"); Err.Message != "" {
		t.Fatal(Err.Message)
	}
	if got, want := localimage.PictureHash([]byte("picture")), source.UploadedHash("Plex"); got != want {
		t.Errorf("hash = %s, want %s", got, want)
	}
}

// waitingServer answers once every media server was asked
type waitingServer struct {
	listedServer
	asked *sync.WaitGroup
}

func (s *waitingServer) ListLibraryImages(ctx context.Context, section models.LibrarySection, seasons, episodes bool, each func(models.ListedImages)) logging.LogErrorInfo {
	if section.Type == "movie" {
		s.asked.Done()
		all := make(chan struct{})
		go func() {
			s.asked.Wait()
			close(all)
		}()
		select {
		case <-all:
		case <-time.After(5 * time.Second):
			return logging.LogErrorInfo{Message: "the other media server wasn't asked"}
		}
	}
	return s.listedServer.ListLibraryImages(ctx, section, seasons, episodes, each)
}

func TestCheckForChangedImagesChecksTheServersAtOnce(t *testing.T) {
	server := &waitingServer{asked: &sync.WaitGroup{}}
	server.images = []models.ListedImages{listedMovie("a")}
	run := setupImageCheck(t, "Jellyfin", server)
	config.Current.MediaServers = append(config.Current.MediaServers, config.Config_MediaServer{ID: "other", Name: "Other", Enabled: true, Type: "Jellyfin", LibraryMap: map[string]string{"Movies": "Movies"}})
	cache.ServerLibraryStore("other").UpdateSection(&models.LibrarySection{LibrarySectionBase: models.LibrarySectionBase{ID: "1", Title: "Movies", Type: "movie"},
		MediaItems: []models.MediaItem{{TMDB_ID: "1", Type: "movie", RatingKey: "100", LibraryTitle: "Movies", Title: "Movie", Year: 2024}}})
	t.Cleanup(func() { cache.ServerLibraryStore("other").ClearAllSections() })
	server.asked.Add(2)
	// Nothing is saved when the second media server waits for the first
	if images := run(t); images["poster"].ServerImageID != "a" {
		t.Errorf("images = %+v, want the main media server's poster", images)
	}
	if images, _ := database.ListAppliedImages(context.Background(), "other"); len(images) != 1 {
		t.Errorf("%d images on the other media server, want 1", len(images))
	}
}

func TestSpotsByLibraryForgetsItemsGoneFromAMediaServer(t *testing.T) {
	previousDelete := deleteAppliedImages
	t.Cleanup(func() {
		deleteAppliedImages = previousDelete
		cache.KeepServerLibraryStores(nil)
	})
	movie := models.MediaItem{TMDB_ID: "1", Type: "movie", RatingKey: "100", LibraryTitle: "Movies"}
	saved := []database.SavedImage{{Item: movie, Image: models.ImageFile{ID: "a", Type: "poster"}}}
	applied := []database.AppliedImage{{TMDB_ID: "1", LibraryTitle: "Movies", ImageType: "poster", ServerID: "emby", SavedAt: time.Now().Unix()}}

	for _, tc := range []struct {
		name       string
		libraryMap map[string]string
		items      []models.MediaItem // In the Films library, nil when it isn't loaded
		wantGone   bool
		wantSpots  int
	}{
		{"on the media server", map[string]string{"Films": "Movies"}, []models.MediaItem{movie}, false, 1},
		{"library matched to another one", map[string]string{"Films": "4K Movies"}, []models.MediaItem{movie}, true, 0},
		{"removed from the media server", map[string]string{"Films": "Movies"}, []models.MediaItem{{TMDB_ID: "9", Type: "movie", RatingKey: "900"}}, true, 0},
		{"library not loaded", map[string]string{"Films": "Movies"}, nil, false, 0},
	} {
		cache.KeepServerLibraryStores(nil)
		if tc.items != nil {
			cache.ServerLibraryStore("emby").UpdateSection(movieSection("Films", tc.items...))
		}
		forgotten := 0
		deleteAppliedImages = func(_ context.Context, images []database.AppliedImage) logging.LogErrorInfo {
			forgotten += len(images)
			return logging.LogErrorInfo{}
		}
		check := &imageCheck{server: config.Config_MediaServer{ID: "emby", Type: "Emby", LibraryMap: tc.libraryMap}, started: time.Now()}
		spots := 0
		for _, library := range check.spotsByLibrary(context.Background(), saved, applied) {
			spots += len(library.spots)
		}
		if (forgotten == 1) != tc.wantGone || spots != tc.wantSpots {
			t.Errorf("%s: forgot %d and checks %d, want gone = %v and %d", tc.name, forgotten, spots, tc.wantGone, tc.wantSpots)
		}
	}
}
