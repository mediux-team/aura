package autodownload

import (
	"aura/cache"
	"aura/config"
	"aura/database"
	downloadqueue "aura/download/queue"
	"aura/logging"
	"aura/mediaserver"
	"aura/mediaserver/localimage"
	"aura/mediux"
	"aura/models"
	"aura/utils"
	"context"
	"fmt"
	"runtime/debug"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

type AutoDownloadResult struct {
	Item           string                  `json:"item"`
	Sets           []AutoDownloadSetResult `json:"sets"`
	OverallResult  string                  `json:"overall_result"`
	OverallMessage string                  `json:"overall_message"`

	fileChangeSkipped bool // An image wasn't downloaded for a file change, as it's already saved in the same place
}

type AutoDownloadSetResult struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Creator string `json:"creator"`
	Result  string `json:"result"`
	Reason  string `json:"reason"`
}

// queuedReason is a set's reason when it queued images: how many, then a line for each reason with its images
func queuedReason(images []ImageFileWithReason) string {
	lines := []string{fmt.Sprintf("%d images queued to download", len(images))}
	titles := []string{}
	names := map[string][]string{}
	for _, image := range images {
		title := image.ReasonTitle
		if title == "" {
			title = "Queued"
		}
		if _, ok := names[title]; !ok {
			titles = append(titles, title)
		}
		names[title] = append(names[title], utils.ImageName(image.ImageFile))
	}
	for _, title := range titles {
		list := names[title]
		// A long list ends with how many more
		if len(list) > 5 {
			list = append(list[:4:4], fmt.Sprintf("%d more", len(names[title])-4))
		}
		lines = append(lines, title+": "+utils.JoinNames(list))
	}
	return strings.Join(lines, "\n")
}

type ImageFileWithReason struct {
	models.ImageFile
	ReasonTitle string
	Reason      string
	Changes     []string // What changed on the media server, like "file path"
	SetChange   bool     // The set's image changed on MediUX
}

func CheckAllItems(ctx context.Context) (Err logging.LogErrorInfo) {
	ctx, checked := downloadqueue.StartAutoRun(ctx, models.SourceAutoDownload)
	defer checked()

	// The rest of the check isn't part of this step
	getCtx, getAllItemAction := logging.AddSubActionToContext(ctx, "Getting all saved sets for AutoDownload Check", logging.LevelDebug)
	out, Err := database.GetAllSavedSets(getCtx, models.DBFilter{ItemsPerPage: -1})
	if Err.Message != "" {
		getAllItemAction.Complete()
		return Err
	}
	getAllItemAction.Donef("%d saved items", len(out.Items))

	mediaserver.GetAllLibrarySectionsAndItems(ctx, true)

	// Items whose sets haven't changed on MediUX use their kept copies
	refreshIndex(ctx)

	startedAt := time.Now()
	counts, outcomes := checkSavedItems(ctx, out.Items, models.SourceAutoDownload)
	recordCheck(ctx, startedAt, counts, outcomes)
	if step := logging.CurrentActionFromContext(ctx); step != nil {
		step.SetOutcomef("%d items checked: %d queued, %d with warnings, %d failed, %d unchanged",
			counts["error"]+counts["warning"]+counts["success"]+counts["skipped"],
			counts["success"], counts["warning"], counts["error"], counts["skipped"])
	}

	// The saved collections' own images
	CheckSavedCollections(ctx, nil, models.SourceAutoDownload)
	// The saved standalone images
	CheckSavedAssets(ctx, models.SourceAutoDownload)
	return logging.LogErrorInfo{}
}

// CheckItemsWithSets checks the saved items with an auto-download set in setIDs.
// It returns how many items were checked.
func CheckItemsWithSets(ctx context.Context, setIDs map[string]bool) (checked int, Err logging.LogErrorInfo) {
	ctx, runChecked := downloadqueue.StartAutoRun(ctx, models.SourceUpdatedSets)
	defer runChecked()

	getCtx, getAllItemAction := logging.AddSubActionToContext(ctx, "Getting saved sets that changed on MediUX", logging.LevelDebug)
	out, Err := database.GetAllSavedSets(getCtx, models.DBFilter{ItemsPerPage: -1})
	if Err.Message != "" {
		getAllItemAction.Complete()
		return 0, Err
	}
	getAllItemAction.Donef("%d saved items", len(out.Items))

	var changed []models.DBSavedItem
	for _, item := range out.Items {
		for _, set := range item.PosterSets {
			if set.AutoDownload && setIDs[set.ID] {
				changed = append(changed, item)
				break
			}
		}
	}
	// The saved collections from the sets that changed
	CheckSavedCollections(ctx, setIDs, models.SourceUpdatedSets)
	if len(changed) == 0 {
		return 0, logging.LogErrorInfo{}
	}

	counts, _ := checkSavedItems(ctx, changed, models.SourceUpdatedSets)
	if step := logging.CurrentActionFromContext(ctx); step != nil {
		step.SetOutcomef("%d items with changed sets checked: %d queued, %d with warnings, %d failed, %d unchanged",
			len(changed), counts["success"], counts["warning"], counts["error"], counts["skipped"])
	}
	return len(changed), logging.LogErrorInfo{}
}

// CheckShowsWithNewEpisodes checks the shows that have a saved set with Auto Download on and season images or titlecards selected.
// It returns how many shows were checked.
func CheckShowsWithNewEpisodes(ctx context.Context, shows []models.MediaItem) (checked int, Err logging.LogErrorInfo) {
	ctx, logAction := logging.AddSubActionToContext(ctx, "Checking Shows with New Episodes", logging.LevelInfo)
	defer logAction.Complete()
	ctx, runChecked := downloadqueue.StartAutoRun(ctx, models.SourceNewEpisodes)
	defer runChecked()

	toCheck := []models.DBSavedItem{}
	for _, show := range shows {
		saved, found, Err := latestSavedItem(ctx, show)
		if Err.Message != "" {
			logAction.SetErrorFromInfo(Err)
			return 0, Err
		}
		if found && slices.ContainsFunc(saved.PosterSets, func(set models.DBPosterSetDetail) bool {
			types := set.SelectedTypes
			return set.AutoDownload && (types.SeasonPoster || types.SeasonBackdrop || types.Titlecard)
		}) {
			toCheck = append(toCheck, saved)
		}
	}

	counts, _ := checkSavedItems(ctx, toCheck, models.SourceNewEpisodes)
	logAction.SetOutcomef("%d of %d shows checked: %d queued, %d with warnings, %d failed, %d unchanged",
		len(toCheck), len(shows), counts["success"], counts["warning"], counts["error"], counts["skipped"])
	return len(toCheck), logging.LogErrorInfo{}
}

// checkSavedItems checks the saved items, and returns how many items had each result, and each item that wasn't skipped.
// source is what started the check, and the items are checked in ctx's run.
func checkSavedItems(ctx context.Context, items []models.DBSavedItem, source string) (map[string]int, []CheckedItem) {
	// Silo has one item for every library it is in, and saving its sets saves them in the other libraries,
	// so an item checked in one library isn't checked again in the others
	toCheck := make([]models.DBSavedItem, 0, len(items))
	skippedSilo := 0
	checkedSiloItems := map[string]bool{}
	for _, item := range items {
		if config.Current.MediaServer.Type == "Silo" && item.MediaItem.RatingKey != "" {
			key := item.MediaItem.RatingKey + "|" + item.MediaItem.Edition
			if checkedSiloItems[key] {
				skippedSilo++
				continue
			}
			checkedSiloItems[key] = true
		}
		toCheck = append(toCheck, item)
	}

	counts, outcomes := checkItems(ctx, toCheck, source)
	counts["skipped"] += skippedSilo
	return counts, outcomes
}

// checkItemsAtOnce is how many saved items the AutoDownload check works on at once
const checkItemsAtOnce = 10

var checkItem = CheckItem

// checkItems checks the saved items several at once, so a slow item doesn't hold up the rest.
// It returns how many items had each result, and each item that wasn't skipped. The items are checked in run's run.
func checkItems(run context.Context, items []models.DBSavedItem, source string) (map[string]int, []CheckedItem) {
	counts := map[string]int{}
	outcomes := []CheckedItem{}
	var (
		mu   sync.Mutex
		wg   sync.WaitGroup
		next = make(chan models.DBSavedItem)
	)
	for range min(checkItemsAtOnce, len(items)) {
		wg.Go(func() {
			for item := range next {
				// Each item is written as soon as it's checked, linked to the check's run
				itemCtx, ld := logging.ItemRun(run, utils.MediaItemInfo(item.MediaItem))
				// Debug until it turns out the item had something to download, so its steps stay at debug too
				itemAction := ld.AddAction(ld.Message, logging.LevelDebug)
				for key, id := range utils.MediaItemIDs(item.MediaItem) {
					itemAction.AppendResult(key, id)
				}
				itemCtx = WithSource(logging.WithCurrentAction(itemCtx, itemAction), source)
				if source == models.SourceAutoDownload {
					itemCtx = mediux.ReuseUnchanged(itemCtx)
				}
				result := checkItem(itemCtx, item)
				itemAction.AppendResult("outcomes", result)
				endItemStep(itemAction, result)
				ld.Log()

				mu.Lock()
				counts[result.OverallResult]++
				if result.OverallResult != "skipped" {
					outcomes = append(outcomes, checkedItem(item.MediaItem, result))
				}
				mu.Unlock()
			}
		})
	}
	for _, item := range items {
		next <- item
	}
	close(next)
	wg.Wait()
	return counts, outcomes
}

// endItemStep says how the item's check went. An item with nothing to download is only shown at the debug level.
func endItemStep(step *logging.LogAction, result AutoDownloadResult) {
	switch result.OverallResult {
	case "success":
		step.Level = logging.LevelInfo
	case "error":
		// The error of a step in it is said with this, otherwise this is the error
		if step.Status != logging.StatusError {
			step.SetError(result.OverallMessage, "", nil)
			return
		}
	case "warning":
		// Each set's warning says what to do about it
		warned := false
		for _, set := range result.Sets {
			if set.Result == "warning" {
				step.AppendWarning("set_"+set.ID, set.Reason)
				warned = true
			}
		}
		if !warned {
			step.AppendWarning("result", result.OverallMessage)
		}
	}
	step.Done(result.OverallMessage)
}

// sourceKey is the context key of what started a check
type sourceKey struct{}

// WithSource is the context of a check started by the source, like models.SourceAutoRecheck
func WithSource(ctx context.Context, source string) context.Context {
	return context.WithValue(ctx, sourceKey{}, source)
}

// sourceOf is what started the check, the Auto Download job when it doesn't say
func sourceOf(ctx context.Context) string {
	if source, ok := ctx.Value(sourceKey{}).(string); ok && source != "" {
		return source
	}
	return models.SourceAutoDownload
}

// CheckItem checks a saved item's sets and queues the images that changed. WithSource on ctx says what started it.
func CheckItem(ctx context.Context, dbItem models.DBSavedItem) (result AutoDownloadResult) {
	result = AutoDownloadResult{}
	result.Item = utils.MediaItemInfo(dbItem.MediaItem)

	defer func() {
		if r := recover(); r != nil {
			if ld := logging.LogDataFromContext(ctx); ld != nil {
				ld.AddPanic(r, debug.Stack())
			} else {
				logging.WritePanic("AutoDownload Check: "+utils.MediaItemInfo(dbItem.MediaItem), r, debug.Stack())
			}
			result = AutoDownloadResult{
				Item:           utils.MediaItemInfo(dbItem.MediaItem),
				OverallResult:  "error",
				OverallMessage: fmt.Sprintf("Panic occurred: %v", r),
			}
		}
	}()

	// The saved sets may have changed since the check started, so use them as they are now
	latest, found, Err := latestSavedItem(ctx, dbItem.MediaItem)
	if Err.Message != "" {
		result.OverallResult = "error"
		result.OverallMessage = "Failed to get the item's saved sets"
		return result
	}
	if !found {
		result.OverallResult = "skipped"
		result.OverallMessage = "The item has no saved sets anymore"
		return result
	}
	dbItem = latest

	// A job already waiting or running for the item downloads what it needs, so it's checked again next time
	if queuedItems(ctx)[dbItem.MediaItem.TMDB_ID+"|"+dbItem.MediaItem.LibraryTitle+"|"+dbItem.MediaItem.Edition] {
		result.OverallResult = "skipped"
		result.OverallMessage = "The item is in the Download Queue, it's checked again next time"
		return result
	}

	// If there are no Poster Sets in the database for this item, we will skip the check process as there is no existing data to compare against, and just return the result
	if len(dbItem.PosterSets) == 0 {
		result.OverallResult = "skipped"
		result.OverallMessage = "No sets in this item, try deleting and re-adding if this is an error"
		return result
	}

	// If none of the Poster Sets are set to be auto-downloaded, we will skip the check process as there is no need to check for updates if we are not going to download anything, and just return the result
	autoDownloadSetExists := false
	for _, s := range dbItem.PosterSets {
		if s.AutoDownload {
			autoDownloadSetExists = true
			break
		}
	}
	if !autoDownloadSetExists {
		result.OverallResult = "skipped"
		result.OverallMessage = "No sets in this item are set to auto-download, try updating the item if this is an error"
		return result
	}

	// Get the base Show Media Item from the cache
	_, actionGetFromCache := logging.AddSubActionToContext(ctx, fmt.Sprintf("Getting %s Item from cache", utils.MediaItemInText(dbItem.MediaItem)), logging.LevelTrace)
	mediaItem, found := cache.LibraryStore.GetMediaItemFromSectionByTMDBIDAndEdition(dbItem.MediaItem.LibraryTitle, dbItem.MediaItem.TMDB_ID, dbItem.MediaItem.Edition)
	if !found || mediaItem == nil {
		// Gone from the media server, it's a warning rather than a failure until it's back or its saved sets are removed
		result.OverallResult = "warning"
		result.OverallMessage = notOnMediaServerMessage()
		actionGetFromCache.AppendWarning("reason", result.OverallMessage)
		actionGetFromCache.Complete()
		return result
	}
	actionGetFromCache.Complete()

	// Get the latest Show Media Item from the media server
	found, Err = mediaserver.GetMediaItemDetails(ctx, mediaItem)
	if Err.Message != "" {
		result.OverallResult = "error"
		result.OverallMessage = "Failed to get latest Media Item details from media server"
		return result
	}
	if !found {
		result.OverallResult = "warning"
		result.OverallMessage = notOnMediaServerMessage()
		return result
	}

	result, updates := checkSets(ctx, *mediaItem, dbItem)

	// One job downloads the changed images of every set
	if len(updates) > 0 {
		if Err := addToQueue(ctx, models.DBSavedItem{MediaItem: *mediaItem, PosterSets: updates, Source: sourceOf(ctx)}); Err.Message != "" {
			result.OverallResult = "error"
			result.OverallMessage = fmt.Sprintf("Failed to add the changed images to the Download Queue: %s", Err.Message)
		}
	} else if result.fileChangeSkipped && result.OverallResult == "skipped" {
		// Nothing is downloaded, so the new file info is saved here. A set that couldn't be checked still needs the old one.
		if Err := updateMediaItemFiles(ctx, *mediaItem); Err.Message != "" {
			logging.Event(ctx, logging.LevelWarn, "Failed to save the item's new file info", map[string]any{"error": Err.Message})
		}
	}
	if len(updates) == 0 {
		saveNewEpisodes(ctx, *mediaItem, dbItem)
	}
	return result
}

// Set in tests
var (
	updateMediaItemFiles = database.UpdateMediaItemFiles
	savedInSamePlace     = localimage.SavedInSamePlace
)

const alreadySavedReason = "The media file changed, but the image is already saved in the same place"

// alreadySavedInPlace is whether a file change doesn't matter for the image: with Apply Images off,
// it would only be saved to the same place again
func alreadySavedInPlace(before, now models.MediaItem, image models.ImageFile) bool {
	return !config.AppliesImages() && savedInSamePlace(before, now, image)
}

// checkSets checks the item's sets against MediUX, and returns each set with the images to download again
func checkSets(ctx context.Context, mediaItem models.MediaItem, dbItem models.DBSavedItem) (result AutoDownloadResult, updates []models.DBPosterSetDetail) {
	switch dbItem.MediaItem.Type {
	case "movie":
		result, updates = handleMovie(ctx, mediaItem, dbItem)
	case "show":
		result, updates = handleShow(ctx, mediaItem, dbItem)
	default:
		result.Item = utils.MediaItemInfo(dbItem.MediaItem)
		result.OverallResult = "error"
		result.OverallMessage = "Unknown media type"
		return result, nil
	}

	// A type several sets wait on goes to one of them when more than one gets it at once
	// Compare against the seasons and episodes the item had before this check.
	updates = oneSetPerNewType(dbItem.MediaItem, dbItem.PosterSets, updates, func() models.FavoriteOrder { return FavoriteOrder(ctx) }, &result)
	return result, updates
}

// queuedUpdate is the set as a Download Queue job saves it, downloading only the images that changed, with why
func queuedUpdate(dbSet models.DBPosterSetDetail, latest models.PosterSet, images []ImageFileWithReason) models.DBPosterSetDetail {
	update := dbSet
	update.PosterSet = latest
	update.OnlyImages = make([]models.QueuedImage, 0, len(images))
	for _, image := range images {
		update.OnlyImages = append(update.OnlyImages, models.QueuedImage{
			ID:          image.ID,
			Type:        image.Type,
			ReasonTitle: image.ReasonTitle,
			Reason:      image.Reason,
			Changes:     image.Changes,
			SetChange:   image.SetChange,
		})
	}
	return update
}

// latestSavedItem is the item's saved sets as they are in the database now
func latestSavedItem(ctx context.Context, item models.MediaItem) (saved models.DBSavedItem, found bool, Err logging.LogErrorInfo) {
	out, Err := getSavedSets(ctx, models.DBFilter{ItemTMDB_ID: item.TMDB_ID, ItemLibraryTitle: item.LibraryTitle, ItemsPerPage: -1})
	if Err.Message != "" {
		return saved, false, Err
	}
	for _, savedItem := range out.Items {
		if savedItem.MediaItem.Edition == item.Edition {
			return savedItem, true, logging.LogErrorInfo{}
		}
	}
	return saved, false, logging.LogErrorInfo{}
}

// Only mark size as changed if the size differs by at least 256KB to avoid minor Media Server metadata/container drift.
// If Old and New sizes are both under 256KB, consider that no change
// If one of the sizes is under 256KB and the other is over, consider that a change regardless of the difference, since that could indicate a change from a stub/small file to a real file or vice versa.
// If both sizes are over 256KB, then check if the difference is over 256KB to consider it a change.
func sizeReallyChanged(newSize int64, oldSize int64) bool {
	const sizeThresholdBytes int64 = 256 * 1024 // 256 KB threshold
	sizeDifference := newSize - oldSize
	if sizeDifference < 0 {
		sizeDifference = -sizeDifference
	}

	if newSize < sizeThresholdBytes && oldSize < sizeThresholdBytes {
		return false
	} else if (newSize < sizeThresholdBytes && oldSize >= sizeThresholdBytes) || (newSize >= sizeThresholdBytes && oldSize < sizeThresholdBytes) {
		return true
	} else if sizeDifference > sizeThresholdBytes {
		return true
	}
	return false
}

func durationReallyChanged(newDuration, oldDuration int64) bool {
	const threshold int64 = 10

	diff := newDuration - oldDuration
	if diff < 0 {
		diff = -diff
	}

	return diff > threshold
}

func sortImagesSliceByType(images []models.ImageFile) {
	sort.SliceStable(images, func(i, j int) bool {
		a := images[i]
		b := images[j]

		// In the order of models.ItemImageTypes, other types last
		typeRank := func(t string) int {
			if i := slices.Index(models.ItemImageTypes, t); i != -1 {
				return i
			}
			return len(models.ItemImageTypes)
		}

		ar, br := typeRank(a.Type), typeRank(b.Type)
		if ar != br {
			return ar < br
		}

		seasonNum := func(img models.ImageFile) int {
			if img.SeasonNumber == nil {
				return -1
			}
			return *img.SeasonNumber
		}

		// For season images and titlecards, sort by season number
		if a.Type == "season_poster" || a.Type == "season_backdrop" || a.Type == "titlecard" {
			as, bs := seasonNum(a), seasonNum(b)
			if as != bs {
				return as < bs
			}
		}

		// Optional: keep titlecards ordered within season
		if a.Type == "titlecard" && b.Type == "titlecard" &&
			a.EpisodeNumber != nil && b.EpisodeNumber != nil &&
			*a.EpisodeNumber != *b.EpisodeNumber {
			return *a.EpisodeNumber < *b.EpisodeNumber
		}

		// Stable fallback
		return a.ID < b.ID
	})
}

func getOverallResults(result *AutoDownloadResult) {
	if len(result.Sets) == 0 {
		result.OverallResult = "skipped"
		result.OverallMessage = "No sets to check"
		return
	} else {
		errorCount := 0
		warningCount := 0
		successCount := 0
		skippedCount := 0
		for _, setResult := range result.Sets {
			switch setResult.Result {
			case "error":
				errorCount++
			case "warning":
				warningCount++
			case "success":
				successCount++
			case "skipped":
				skippedCount++
			}
		}
		if errorCount > 0 {
			result.OverallResult = "error"
			result.OverallMessage = fmt.Sprintf("%d sets had errors, %d sets were successful, %d sets were skipped", errorCount, successCount, skippedCount)
		} else if warningCount > 0 {
			result.OverallResult = "warning"
			result.OverallMessage = fmt.Sprintf("%d sets had warnings, %d sets were successful, %d sets were skipped", warningCount, successCount, skippedCount)
		} else if successCount > 0 {
			result.OverallResult = "success"
			result.OverallMessage = fmt.Sprintf("%d sets were successful, %d sets were skipped", successCount, skippedCount)
		} else {
			result.OverallResult = "skipped"
			result.OverallMessage = "All sets were skipped, no changes detected that require redownloading images"
		}
	}
}

// formatReasonDate is a date for a reason, in the server's time zone, as MediUX dates are in UTC
func formatReasonDate(t time.Time) string {
	return utils.FormatDisplayDate(t)
}

func checkImageDates(
	image models.ImageFile,
	dbSet *models.DBPosterSetDetail,
	oldImageByKey map[string]models.ImageFile,
	imagesToRedownload *[]ImageFileWithReason,
	check *ImageCheckResult,
) {
	key := image.Type + "|" + image.ID
	matchingOldImage, found := oldImageByKey[key]

	if !found {
		check.Outcome = "redownload"
		check.Reason = fmt.Sprintf(
			"New image added to set since last download\nImage Updated New: %s\nLast Downloaded: %s",
			formatReasonDate(image.Modified),
			formatReasonDate(dbSet.LastDownloaded),
		)
		check.Details = map[string]any{
			"image_modified_new": formatReasonDate(image.Modified),
			"last_downloaded":    formatReasonDate(dbSet.LastDownloaded),
		}
		*imagesToRedownload = append(*imagesToRedownload, ImageFileWithReason{
			ImageFile:   image,
			ReasonTitle: "New Image in Set",
			Reason:      check.Reason,
			SetChange:   true,
		})
		return
	}

	check.Details = map[string]any{
		"image_modified_new": formatReasonDate(image.Modified),
		"image_modified_old": formatReasonDate(matchingOldImage.Modified),
		"last_downloaded":    formatReasonDate(dbSet.LastDownloaded),
	}

	if !image.Modified.Equal(matchingOldImage.Modified) && image.Modified.After(matchingOldImage.Modified) {
		check.Outcome = "redownload"
		check.Reason = fmt.Sprintf(
			"Image modified date is newer than previous image\nImage Updated New: %s\nImage Updated Old: %s",
			formatReasonDate(image.Modified),
			formatReasonDate(matchingOldImage.Modified),
		)
		*imagesToRedownload = append(*imagesToRedownload, ImageFileWithReason{
			ImageFile:   image,
			ReasonTitle: "Image Updated",
			Reason:      check.Reason,
			SetChange:   true,
		})
		return
	} else if image.Modified.After(dbSet.LastDownloaded) {
		check.Outcome = "redownload"
		check.Reason = fmt.Sprintf(
			"Image modified date is newer than last downloaded date\nImage Updated New: %s\nLast Downloaded: %s",
			formatReasonDate(image.Modified),
			formatReasonDate(dbSet.LastDownloaded),
		)

		*imagesToRedownload = append(*imagesToRedownload, ImageFileWithReason{
			ImageFile:   image,
			ReasonTitle: "Image Updated Since Last Download",
			Reason:      check.Reason,
			SetChange:   true,
		})
		return
	}

	check.Outcome = "skipped"
	check.Reason = "No changes detected"
}

var setRemovedFromMediux = database.SetRemovedFromMediux // Set in tests

// saveSetRemoved keeps whether the saved set is still on MediUX when that changed, from getting it. wasRemoved is what's saved.
func saveSetRemoved(ctx context.Context, setID string, wasRemoved bool, fetchErr logging.LogErrorInfo) {
	removed := mediux.IsNotFound(fetchErr)
	// Another error doesn't say whether it's there
	if removed == wasRemoved || (fetchErr.Message != "" && !removed) {
		return
	}
	if Err := setRemovedFromMediux(ctx, setID, removed); Err.Message != "" {
		logging.Event(ctx, logging.LevelWarn, Err.Message, Err.Detail)
	}
}

// setFetchFailed is a set's result when MediUX didn't send it. A set removed from MediUX is a warning that says what to do.
func setFetchFailed(setID string, Err logging.LogErrorInfo) (result, reason string) {
	if mediux.IsNotFound(Err) {
		return "warning", fmt.Sprintf("Set %s is no longer on MediUX. Remove it from the item's saved sets, or pick another set.", setID)
	}
	return "error", "Failed to get latest set details from MediUX: " + Err.Message
}

// notOnMediaServerMessage says a saved item isn't on the main media server, and what happens to its saved sets
func notOnMediaServerMessage() string {
	message := "Not on the media server anymore, it's checked again when it's back."
	switch days := config.Current.UserPreferences.RemoveMissingSavedItemsAfterDays; {
	case days == 1:
		return message + " Its saved sets are removed after 1 day missing."
	case days > 1:
		return message + fmt.Sprintf(" Its saved sets are removed after %d days missing.", days)
	}
	return message + " Delete its saved sets on the Saved Items page if it was removed."
}
