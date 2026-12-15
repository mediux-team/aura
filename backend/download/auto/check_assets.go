package autodownload

import (
	"aura/cache"
	"aura/database"
	"aura/logging"
	"aura/mediux"
	"aura/models"
	"context"
	"fmt"
)

// Set in tests
var (
	listSavedAssets      = database.ListSavedAssets
	markSavedAssetGone   = database.MarkSavedAssetRemoved
	getAsset             = mediux.GetAsset
	getStandaloneAssets  = mediux.GetStandaloneAssets
	findLibraryMediaItem = func(libraryTitle, tmdbID, edition string) (*models.MediaItem, bool) {
		return cache.LibraryStore.GetMediaItemFromSectionByTMDBIDAndEdition(libraryTitle, tmdbID, edition)
	}
)

// CheckSavedAssets checks the saved standalone images with Auto Download on, and queues the ones that changed on MediUX.
// MediUX gives a replaced image a new ID, so a gone image is replaced by the same creator's only newer image for its spot.
func CheckSavedAssets(ctx context.Context, source string) {
	ctx, logAction := logging.AddSubActionToContext(ctx, "Checking saved standalone images", logging.LevelInfo)
	defer logAction.Complete()

	saved, Err := listSavedAssets(ctx, database.SavedAssetsFilter{AutoDownload: true})
	if Err.Message != "" {
		logAction.SetErrorFromInfo(Err)
		return
	}
	byItem := map[string][]models.SavedAsset{}
	order := []string{}
	for _, asset := range saved {
		key := asset.TMDB_ID + "|" + asset.LibraryTitle + "|" + asset.Edition
		if _, ok := byItem[key]; !ok {
			order = append(order, key)
		}
		byItem[key] = append(byItem[key], asset)
	}

	queued, removed := 0, 0
	queuedNow := queuedItems(ctx)
	for _, key := range order {
		assets := byItem[key]
		first := assets[0]
		// A job already waiting or running for the item downloads what it needs
		if queuedNow[key] {
			continue
		}
		mediaItem, found := findLibraryMediaItem(first.LibraryTitle, first.TMDB_ID, first.Edition)
		if !found || mediaItem == nil {
			logAction.AppendWarning(key, "The item isn't in the library anymore, its standalone images weren't checked")
			continue
		}
		updates, gone := checkItemAssets(ctx, *mediaItem, assets)
		removed += gone
		if len(updates) == 0 {
			continue
		}
		if Err := addToQueue(ctx, models.DBSavedItem{MediaItem: *mediaItem, Assets: updates, Source: source}); Err.Message != "" {
			logAction.AppendWarning(key, "Failed to add the standalone images to the Download Queue: "+Err.Message)
			continue
		}
		queued += len(updates)
	}
	logAction.SetOutcomef("%d standalone images checked: %d queued, %d removed from MediUX", len(saved), queued, removed)
}

// checkItemAssets is the item's standalone images that changed on MediUX, and how many are gone without a replacement
func checkItemAssets(ctx context.Context, item models.MediaItem, assets []models.SavedAsset) (updates []models.QueuedAsset, gone int) {
	for _, saved := range assets {
		latest, found, Err := getAsset(ctx, saved.ImageFile)
		if Err.Message != "" {
			logging.Event(ctx, logging.LevelWarn, "Failed to check the standalone image on MediUX", map[string]any{"asset_id": saved.ID, "error": Err.Message})
			continue
		}
		if found {
			if latest.Modified.After(saved.Modified) {
				updates = append(updates, models.QueuedAsset{
					StandaloneAsset: latest,
					AutoDownload:    saved.AutoDownload,
					ReasonTitle:     "Image Updated",
					Reason: fmt.Sprintf("The standalone image was updated on MediUX\nImage Updated New: %s\nImage Updated Old: %s",
						formatReasonDate(latest.Modified), formatReasonDate(saved.Modified)),
				})
			}
			continue
		}
		if saved.Removed {
			continue
		}
		if replacement, ok := replacementAsset(ctx, item, saved); ok {
			updates = append(updates, models.QueuedAsset{
				StandaloneAsset: replacement,
				AutoDownload:    saved.AutoDownload,
				ReasonTitle:     "Replaced on MediUX",
				Reason:          fmt.Sprintf("%s replaced the standalone image on MediUX\nUploaded: %s", replacement.Creator, formatReasonDate(replacement.Created)),
			})
			continue
		}
		gone++
		if Err := markSavedAssetGone(ctx, saved.RowID); Err.Message != "" {
			logging.Event(ctx, logging.LevelWarn, "Failed to mark the standalone image as removed", map[string]any{"asset_id": saved.ID, "error": Err.Message})
		}
	}
	return updates, gone
}

// replacementAsset is the same creator's standalone image for the saved image's spot, uploaded after it, when there's exactly one
func replacementAsset(ctx context.Context, item models.MediaItem, saved models.SavedAsset) (models.StandaloneAsset, bool) {
	// A title's own images don't need its seasons
	seasons := map[int]bool{}
	if saved.SeasonNumber != nil {
		seasons[*saved.SeasonNumber] = true
	}
	assets, Err := getStandaloneAssets(ctx, item.Type, item.TMDB_ID, seasons)
	if Err.Message != "" {
		return models.StandaloneAsset{}, false
	}
	spot := models.ImageSpot(saved.ImageFile)
	var match []models.StandaloneAsset
	for _, asset := range assets {
		if asset.Creator == saved.Creator && models.ImageSpot(asset.ImageFile) == spot && asset.ID != saved.ID && asset.Created.After(saved.Created) {
			match = append(match, asset)
		}
	}
	if len(match) != 1 {
		return models.StandaloneAsset{}, false
	}
	return match[0], true
}
