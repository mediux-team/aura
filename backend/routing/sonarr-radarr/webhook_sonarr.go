package routes_sonarr_radarr

import (
	"aura/cache"
	"aura/database"
	downloadqueue "aura/download/queue"
	"aura/logging"
	"aura/mediaserver"
	"aura/mediux"
	"aura/models"
	"aura/utils"
	"aura/utils/httpx"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Set in tests
var getShowDetails = mediaserver.GetMediaItemDetails

type SonarrWebHookOnUpgradePayload struct {
	DeletedFiles []SonarrFile    `json:"deletedFiles"`
	RenamedFiles []SonarrFile    `json:"renamedEpisodeFiles"` // Only for renames, which don't have Episodes
	EpisodeFile  SonarrFile      `json:"episodeFile"`
	Episodes     []SonarrEpisode `json:"episodes"`
	EventType    string          `json:"eventType"`
	InstanceName string          `json:"instanceName"`
	IsUpgrade    bool            `json:"isUpgrade"`
	Series       SonarrSeries    `json:"series"`
}

type SonarrFile struct {
	Path         string `json:"path"`
	RelativePath string `json:"relativePath"`
}

type SonarrEpisode struct {
	EpisodeNumber int `json:"episodeNumber"`
	SeasonNumber  int `json:"seasonNumber"`
}

type SonarrSeries struct {
	Path   string `json:"path"`
	Title  string `json:"title"`
	TmdbID int    `json:"tmdbId"`
}

// kind is what Sonarr did with the files: Download, Upgrade or Rename
func (payload SonarrWebHookOnUpgradePayload) kind() string {
	switch {
	case payload.EventType == "Rename":
		return "Rename"
	case payload.IsUpgrade:
		return "Upgrade"
	}
	return "Download"
}

type mediaItemFetchInfo struct {
	FromCache bool
	FetchErr  string
	CacheHit  bool
}

// SonarrWebhookHandler godoc
// @Summary      Sonarr/Radarr Webhook
// @Description  Receives Sonarr's "On File Import", "On File Upgrade" and "On Rename" webhook events. Requires HTTP Basic Auth since Sonarr/Radarr's built-in Webhook connection type has no custom-header support - set the Username field to anything, and the Password field to your aura API key (Settings > Auth).
// @Tags         Sonarr/Radarr
// @Accept       json
// @Security     BasicAuth
// @Failure      401  {object}  httpx.UnauthorizedResponse "Unauthorized - missing or invalid Basic Auth"
// @Success      200  {object}  httpx.JSONResponse
// @Router       /api/sonarr/webhook [post]
func SonarrWebhookHandler(w http.ResponseWriter, r *http.Request) {
	ctx, ld := logging.CreateLoggingContext(r.Context(), r.URL.Path)
	logAction := ld.AddAction("Handle Sonarr Webhook", logging.LevelInfo)
	ctx = logging.WithCurrentAction(ctx, logAction)

	// Get the Library from the URL params
	libraryTitle := r.URL.Query().Get("library")
	if libraryTitle == "" {
		logAction.SetError("Missing library parameter", "The 'library' URL parameter is required", nil)
		httpx.SendResponse(w, ld, nil)
		return
	}

	// Decode into typed struct
	var payload SonarrWebHookOnUpgradePayload
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		http.Error(w, "Invalid payload", http.StatusBadRequest)
		return
	}

	// Run Validation on Payload to determine if we could/should proceed
	// We only want to run this when EventType is Download or Rename
	if payload.EventType != "Download" && payload.EventType != "Rename" {
		logAction.AppendResult("event_type", payload.EventType)
		w.WriteHeader(http.StatusOK)
		return
	} else if payload.Series == (SonarrSeries{}) || payload.Series.TmdbID == 0 {
		logAction.AppendResult("series_info", "missing or invalid")
		w.WriteHeader(http.StatusOK)
		return
	} else if payload.EventType == "Rename" && len(payload.RenamedFiles) == 0 {
		logAction.AppendResult("renamed_files", "no renamed files in payload")
		w.WriteHeader(http.StatusOK)
		return
	} else if payload.EventType == "Download" && len(payload.Episodes) == 0 {
		logAction.AppendResult("episodes_info", "no episodes in payload")
		w.WriteHeader(http.StatusOK)
		return
	}

	// Now we want to check if this TMDB ID + Library Title exists in the aura DB
	dbFilter := models.DBFilter{
		ItemTMDB_ID:      strconv.Itoa(payload.Series.TmdbID),
		ItemLibraryTitle: libraryTitle,
	}

	db, Err := database.GetAllSavedSets(ctx, dbFilter)
	if Err.Message != "" {
		httpx.SendResponse(w, ld, nil)
		return
	}

	// The show's saved standalone images with Auto Download on
	assets := []models.SavedAsset{}
	savedAssets, Err := database.ListSavedAssets(ctx, database.SavedAssetsFilter{TMDB_ID: dbFilter.ItemTMDB_ID, LibraryTitle: libraryTitle})
	if Err.Message != "" {
		logAction.AppendWarning("standalone_images", "Failed to get the saved standalone images: "+Err.Message)
	}
	for _, asset := range savedAssets {
		if asset.AutoDownload && !asset.Removed {
			assets = append(assets, asset)
		}
	}

	if len(db.Items) == 0 && len(assets) == 0 {
		logAction.AppendResult("items_found", 0)
		w.WriteHeader(http.StatusOK)
		return
	} else if len(db.Items) == 0 {
		// Only standalone images are saved for the show
		item, found := cache.LibraryStore.GetMediaItemFromSectionByTMDBIDAndEdition(libraryTitle, dbFilter.ItemTMDB_ID, assets[0].Edition)
		if !found || item == nil {
			logAction.AppendResult("items_found", 0)
			w.WriteHeader(http.StatusOK)
			return
		}
		db.Items = []models.DBSavedItem{{MediaItem: *item}}
	} else if len(db.Items) > 1 {
		logAction.SetError("Multiple DB items found", "Multiple items matched the TMDB ID and Library Title. This should not happen.", map[string]any{
			"items_found":   len(db.Items),
			"library_title": libraryTitle,
			"tmdb_id":       payload.Series.TmdbID,
		})
		httpx.SendResponse(w, ld, nil)
		return
	}

	dbItem := db.Items[0]

	// Validate the DB Item Media Item details to ensure it has the necessary info to proceed
	if dbItem.MediaItem.TMDB_ID == "" || dbItem.MediaItem.Title == "" || dbItem.MediaItem.LibraryTitle == "" || dbItem.MediaItem.RatingKey == "" {
		logAction.SetError("DB item is missing necessary media item info", "The DB item must have a MediaItem with TMDB_ID, Title, LibraryTitle, and RatingKey", map[string]any{
			"db_item": dbItem,
		})
		httpx.SendResponse(w, ld, nil)
		return
	}

	// Validate the DB Item Poster Sets to ensure it has the necessary info to proceed
	if len(dbItem.PosterSets) == 0 && len(assets) == 0 {
		logAction.SetError("DB item is missing poster sets", "The DB item must have at least one poster set to proceed", map[string]any{
			"db_item": dbItem,
		})
		httpx.SendResponse(w, ld, nil)
		return
	}

	// If we made it here, we can proceed with processing the webhook event
	// We will respond to Sonarr immediately and then continue processing the event in the background since Sonarr only cares about the response status code and not the response body

	// Respond to Sonarr immediately
	w.WriteHeader(http.StatusOK)

	// Nothing to do unless a set has season posters, season backdrops or titlecards selected
	seasonImagesSelected := false
	titlecardsSelected := false
	for _, posterSet := range dbItem.PosterSets {
		if posterSet.SelectedTypes.SeasonPoster || posterSet.SelectedTypes.SeasonBackdrop {
			seasonImagesSelected = true
		}
		if posterSet.SelectedTypes.Titlecard {
			titlecardsSelected = true
		}
	}

	for _, asset := range assets {
		seasonImagesSelected = seasonImagesSelected || asset.Type == "season_poster" || asset.Type == "season_backdrop"
		titlecardsSelected = titlecardsSelected || asset.Type == "titlecard"
	}

	if !seasonImagesSelected && !titlecardsSelected {
		logAction.AppendResult("background_processing_skipped", true)
		logAction.AppendResult("reason", "No season posters, season backdrops or titlecards selected in any poster set")
		return
	}

	// The background run is linked to the webhook's request
	batchSonarrWebhook(logging.FollowUp(ctx), payload, dbItem, assets)
}

func processSonarrDownloadEvent(ctx context.Context, payload SonarrWebHookOnUpgradePayload, dbItem models.DBSavedItem, savedAssets []models.SavedAsset) {
	// Get the base Show Media Item from the cache
	_, actionGetFromCache := logging.AddSubActionToContext(ctx, fmt.Sprintf("Getting %s Item from cache", utils.MediaItemInfo(dbItem.MediaItem)), logging.LevelTrace)
	mediaItem, found := cache.LibraryStore.GetMediaItemFromSectionByTMDBIDAndEdition(dbItem.MediaItem.LibraryTitle, dbItem.MediaItem.TMDB_ID, dbItem.MediaItem.Edition)
	if !found || mediaItem == nil {
		actionGetFromCache.SetError("Media Item not found in cache", "Try refreshing the cache if this issue persists", nil)
		actionGetFromCache.Complete()
		return
	}
	actionGetFromCache.Complete()

	missing, ok := getSonarrShow(ctx, mediaItem, payload.RenamedFiles)
	if !ok {
		return
	}
	if payload.kind() == "Rename" {
		payload.Episodes = renamedEpisodes(ctx, *mediaItem, payload.RenamedFiles, missing)
		if len(payload.Episodes) == 0 {
			return
		}
	}

	reasonTitle := "New Download"
	reason := "Sonarr downloaded the episode, so aura applied its titlecard."
	switch payload.kind() {
	case "Upgrade":
		reasonTitle = "Upgrade"
		reason = "Sonarr upgraded the episode file, so aura applied its titlecard again."
	case "Rename":
		reasonTitle = "Rename"
		reason = "Sonarr renamed the episode file, so aura applied its titlecard again."
	}

	updates := []models.DBPosterSetDetail{}
	for _, dbSet := range dbItem.PosterSets {
		if !dbSet.SelectedTypes.SeasonPoster && !dbSet.SelectedTypes.SeasonBackdrop && !dbSet.SelectedTypes.Titlecard {
			continue
		}

		// Get the latest set details from MediUX
		mediuxSet, _, Err := mediux.GetShowSetByID(ctx, dbSet.ID, mediaItem.LibraryTitle, mediaItem.Edition)
		if Err.Message != "" {
			logging.Event(ctx, logging.LevelError, fmt.Sprintf("Error fetching set details from MediUX for set ID %s: %s", dbSet.ID, Err.Message), nil)
			continue
		}

		// If the set doesn't have any images, then we can skip it since there is nothing to download
		if len(mediuxSet.Images) == 0 {
			logging.Event(ctx, logging.LevelDebug, fmt.Sprintf("Skipping set ID %s because it doesn't have any images", dbSet.ID), nil)
			continue
		}

		_, actionCheck := logging.AddSubActionToContext(ctx, "Checking which images to download for this Sonarr event", logging.LevelTrace)
		imagesToDownload := sonarrImages(ctx, payload, dbItem.MediaItem, dbSet, mediuxSet.Images)
		if len(imagesToDownload) == 0 {
			logging.Event(ctx, logging.LevelDebug, fmt.Sprintf("No images to download for set ID %s for any of the episodes in the Sonarr payload, skipping", dbSet.ID), nil)
			continue
		}
		actionCheck.AppendResult(fmt.Sprintf("images_to_download_for_set_%s", dbSet.ID), len(imagesToDownload))
		actionCheck.Complete()

		// Only the images for the episodes, the set is saved with its latest images
		update := dbSet
		update.PosterSet = mediuxSet.PosterSet
		update.OnlyImages = nil
		for _, image := range imagesToDownload {
			if _, queued := update.QueuedImage(image); queued {
				continue
			}
			update.OnlyImages = append(update.OnlyImages, models.QueuedImage{ID: image.ID, Type: image.Type, ReasonTitle: reasonTitle, Reason: reason})
		}
		updates = append(updates, update)
	}

	assets := sonarrAssets(ctx, payload, dbItem.MediaItem, savedAssets, reasonTitle, reason)
	if len(updates) == 0 && len(assets) == 0 {
		return
	}
	if Err := downloadqueue.AddToQueue(ctx, models.DBSavedItem{MediaItem: *mediaItem, PosterSets: updates, Assets: assets, Source: models.SourceSonarrWebhook}); Err.Message != "" {
		logging.Event(ctx, logging.LevelError, "Failed to add the Sonarr images to the Download Queue", map[string]any{"item": utils.MediaItemInfo(*mediaItem), "error": Err.Message})
	}
}

// getSonarrShow gets the show's details from the media server, trying again until it has the show and its renamed files.
// missing is the renamed files it still doesn't have after the last try.
func getSonarrShow(ctx context.Context, mediaItem *models.MediaItem, renamed []SonarrFile) (missing []SonarrFile, ok bool) {
	_, actionGetFromMediaServer := logging.AddSubActionToContext(
		ctx,
		fmt.Sprintf("Getting %s Item details from MediaServer", utils.MediaItemInfo(*mediaItem)),
		logging.LevelTrace,
	)

	retrySleep := 10 * time.Second
	maxRetries := 6

	for attempt := 1; attempt <= maxRetries; attempt++ {
		found, Err := getShowDetails(ctx, mediaItem)
		loaded := Err.Message == "" && found
		if loaded {
			_, missing = matchRenamedFiles(*mediaItem, renamed)
		}
		if loaded && (len(missing) == 0 || attempt == maxRetries) {
			actionGetFromMediaServer.AppendResult("attempt", attempt)
			actionGetFromMediaServer.Complete()
			return missing, true
		}

		if Err.Message != "" {
			actionGetFromMediaServer.AppendWarning(
				fmt.Sprintf("attempt_%d_error", attempt),
				Err.Message,
			)
		} else if loaded {
			actionGetFromMediaServer.AppendWarning(
				fmt.Sprintf("attempt_%d_renamed_files", attempt),
				fmt.Sprintf("%d renamed files not found yet", len(missing)),
			)
		} else {
			actionGetFromMediaServer.AppendWarning(
				fmt.Sprintf("attempt_%d_not_found", attempt),
				"Media item not found yet",
			)
		}

		// No more retries left
		if attempt == maxRetries {
			actionGetFromMediaServer.SetError(
				"Media item not found after retries",
				"The media server did not return the item within retry window",
				map[string]any{
					"max_retries": maxRetries,
					"retry_sleep": retrySleep.String(),
					"item":        utils.MediaItemInfo(*mediaItem),
				},
			)
			actionGetFromMediaServer.Complete()
			return nil, false
		}

		_, retrySleepAction := logging.AddSubActionToContext(
			ctx,
			fmt.Sprintf("Media item not ready; sleeping %v before retry %d/%d", retrySleep, attempt, maxRetries),
			logging.LevelTrace,
		)
		time.Sleep(retrySleep)
		retrySleepAction.Complete()
	}
	return missing, false
}

// sonarrAssets are the saved standalone images for the episodes in the Sonarr payload, picked like a set's images
func sonarrAssets(ctx context.Context, payload SonarrWebHookOnUpgradePayload, savedItem models.MediaItem, saved []models.SavedAsset, reasonTitle, reason string) []models.QueuedAsset {
	images := make([]models.ImageFile, 0, len(saved))
	byID := map[string]models.SavedAsset{}
	for _, asset := range saved {
		images = append(images, asset.ImageFile)
		byID[asset.ID] = asset
	}
	allSeasonTypes := models.DBPosterSetDetail{SelectedTypes: models.SelectedTypes{SeasonPoster: true, SeasonBackdrop: true, Titlecard: true}}
	assets := []models.QueuedAsset{}
	for _, image := range sonarrImages(ctx, payload, savedItem, allSeasonTypes, images) {
		asset := byID[image.ID]
		assets = append(assets, models.QueuedAsset{StandaloneAsset: asset.StandaloneAsset, AutoDownload: asset.AutoDownload, ReasonTitle: reasonTitle, Reason: reason})
	}
	return assets
}

// sonarrImages are the set's images for the episodes in the Sonarr payload:
// - A new download of a season aura hadn't seen gets the season's poster and backdrop, when selected. Specials are season 0.
// - The episode gets its titlecard, when selected.
func sonarrImages(ctx context.Context, payload SonarrWebHookOnUpgradePayload, savedItem models.MediaItem, dbSet models.DBPosterSetDetail, images []models.ImageFile) []models.ImageFile {
	var imagesToDownload []models.ImageFile
	added := map[string]bool{}
	add := func(image models.ImageFile) {
		// Episodes of the same season share its poster and backdrop
		if !added[image.Type+"|"+image.ID] {
			added[image.Type+"|"+image.ID] = true
			imagesToDownload = append(imagesToDownload, image)
		}
	}
	for _, sonarrEpisode := range payload.Episodes {
		seasonNumber := sonarrEpisode.SeasonNumber
		episodeNumber := sonarrEpisode.EpisodeNumber

		// A season the saved item already has isn't new, so its season images aren't applied again
		seasonInDBItem := false
		if savedItem.Series != nil {
			for _, season := range savedItem.Series.Seasons {
				if season.SeasonNumber == seasonNumber {
					seasonInDBItem = true
					break
				}
			}
		}

		for _, seasonType := range []string{"season_poster", "season_backdrop"} {
			if !dbSet.SelectedTypes.Has(seasonType) || payload.IsUpgrade || seasonInDBItem {
				continue
			}
			found := false
			for _, image := range images {
				if image.Type == seasonType && image.SeasonNumber != nil && *image.SeasonNumber == seasonNumber {
					add(image)
					found = true
					break
				}
			}
			if !found {
				logging.Event(ctx, logging.LevelDebug, fmt.Sprintf("No %s found in set ID %s for season %d, skipping it for this episode", strings.ReplaceAll(seasonType, "_", " "), dbSet.ID, seasonNumber), nil)
			}
		}

		if dbSet.SelectedTypes.Titlecard {
			var titlecardImage *models.ImageFile
			for _, image := range images {
				if image.Type == "titlecard" && image.SeasonNumber != nil && *image.SeasonNumber == seasonNumber && image.EpisodeNumber != nil && *image.EpisodeNumber == episodeNumber {
					titlecardImage = &image
					break
				}
			}

			if titlecardImage != nil {
				add(*titlecardImage)
			} else {
				logging.Event(ctx, logging.LevelDebug, fmt.Sprintf("No titlecard found in set ID %s for season %d episode %d, skipping titlecard download for this episode", dbSet.ID, seasonNumber, episodeNumber), nil)
			}
		}
	}
	return imagesToDownload
}
