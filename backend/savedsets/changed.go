package savedsets

import (
	"aura/cache"
	"aura/database"
	"aura/models"
	"aura/utils"
	"context"
	"errors"
	"fmt"
	"slices"
)

// Replaced in tests
var (
	listChangedImages = database.ListChangedImages
	keepChangedImages = database.KeepChangedImages
	listSavedAssets   = database.ListSavedAssets
	getMediaItem      = func(asset models.SavedAsset) (*models.MediaItem, bool) {
		return cache.LibraryStore.GetMediaItemFromSectionByTMDBIDAndEdition(asset.LibraryTitle, asset.TMDB_ID, asset.Edition)
	}
)

// errNothingChanged is for an item without changed images, which is skipped
var errNothingChanged = errors.New("no images changed on a media server")

// changedReasons is why each changed image is applied again, by its spot, like "Changed on Plex and Emby"
func changedReasons(changed []database.ItemChangedImage) map[string]string {
	servers := map[string][]string{}
	for _, image := range changed {
		if spot := image.Spot(); !slices.Contains(servers[spot], image.ServerName) {
			servers[spot] = append(servers[spot], image.ServerName)
		}
	}
	reasons := map[string]string{}
	for spot, names := range servers {
		reasons[spot] = "Changed on " + utils.JoinNames(names)
	}
	return reasons
}

// applyAgainJob is the Download Queue job that applies the changed images of the item's saved sets again.
// An image more than one set has comes from the set downloaded last.
func applyAgainJob(item models.DBSavedItem, changed []database.ItemChangedImage) models.DBSavedItem {
	reasons := changedReasons(changed)
	type owner struct {
		set   int
		image models.ImageFile
	}
	owners := map[string]owner{}
	for i, set := range item.PosterSets {
		for _, image := range set.Images {
			spot := models.ImageSpot(image)
			if reasons[spot] == "" || !models.ImageIsSelected(item.MediaItem, set.SelectedTypes, image) {
				continue
			}
			if before, ok := owners[spot]; ok && item.PosterSets[before.set].LastDownloaded.After(set.LastDownloaded) {
				continue
			}
			owners[spot] = owner{i, image}
		}
	}

	job := models.DBSavedItem{MediaItem: item.MediaItem, Source: models.SourceApplyAgain}
	for i, set := range item.PosterSets {
		set.OnlyImages = nil
		for _, image := range set.Images {
			spot := models.ImageSpot(image)
			if owned, ok := owners[spot]; ok && owned.set == i && owned.image.ID == image.ID {
				set.OnlyImages = append(set.OnlyImages, models.QueuedImage{ID: image.ID, Type: image.Type, ReasonTitle: reasons[spot]})
			}
		}
		if len(set.OnlyImages) > 0 {
			job.PosterSets = append(job.PosterSets, set)
		}
	}
	return job
}

// applyChangedAgain queues the changed images of the item's saved sets
func applyChangedAgain(ctx context.Context, item models.DBSavedItem, changed []database.ItemChangedImage) error {
	if len(changed) == 0 {
		return errNothingChanged
	}
	job := applyAgainJob(item, changed)
	if len(job.PosterSets) == 0 {
		return errNothingChanged
	}
	return infoError(addToQueue(ctx, job))
}

// keepCurrentImages accepts the images the media servers show now
func keepCurrentImages(ctx context.Context, changed []database.ItemChangedImage) error {
	if len(changed) == 0 {
		return errNothingChanged
	}
	return infoError(keepChangedImages(ctx, changed))
}

// changedByItem is the changed images of the saved items' sets, or of their standalone images
func changedByItem(ctx context.Context, standalone bool) (map[database.SavedItemKey][]database.ItemChangedImage, error) {
	images, Err := listChangedImages(ctx)
	if Err.Message != "" {
		return nil, infoError(Err)
	}
	byItem := map[database.SavedItemKey][]database.ItemChangedImage{}
	for _, image := range images {
		if image.Standalone == standalone {
			byItem[image.Key()] = append(byItem[image.Key()], image)
		}
	}
	return byItem, nil
}

// AssetsResult is what Apply Again or Keep Current Image did for saved standalone images
type AssetsResult struct {
	Done     int      `json:"done"`               // Standalone images it was done for
	Warnings []string `json:"warnings,omitempty"` // Items it couldn't be done for
}

// ChangedAssets applies the saved standalone images that changed on a media server again, or keeps the current images.
// Images that didn't change are skipped.
func ChangedAssets(ctx context.Context, action string, rowIDs []int64) (result AssetsResult, err error) {
	if action != ActionApplyAgain && action != ActionKeepCurrent {
		return result, fmt.Errorf("unknown action %q", action)
	}
	byItem, err := changedByItem(ctx, true)
	if err != nil {
		return result, err
	}
	saved, Err := listSavedAssets(ctx, database.SavedAssetsFilter{})
	if Err.Message != "" {
		return result, infoError(Err)
	}

	type itemAssets struct {
		assets  []models.SavedAsset
		changed []database.ItemChangedImage
	}
	chosen := map[database.SavedItemKey]*itemAssets{}
	order := []database.SavedItemKey{}
	for _, asset := range saved {
		if !slices.Contains(rowIDs, asset.RowID) {
			continue
		}
		key := database.SavedItemKey{TMDB_ID: asset.TMDB_ID, LibraryTitle: asset.LibraryTitle, Edition: asset.Edition}
		changed := []database.ItemChangedImage{}
		for _, image := range byItem[key] {
			if image.Spot() == models.ImageSpot(asset.ImageFile) {
				changed = append(changed, image)
			}
		}
		if len(changed) == 0 {
			continue
		}
		if chosen[key] == nil {
			chosen[key] = &itemAssets{}
			order = append(order, key)
		}
		chosen[key].assets = append(chosen[key].assets, asset)
		chosen[key].changed = append(chosen[key].changed, changed...)
	}

	for _, key := range order {
		item := chosen[key]
		title := item.assets[0].ItemTitle
		if action == ActionKeepCurrent {
			if err := keepCurrentImages(ctx, item.changed); err != nil {
				return result, err
			}
			result.Done += len(item.assets)
			continue
		}
		mediaItem, found := getMediaItem(item.assets[0])
		if !found || mediaItem == nil {
			result.Warnings = append(result.Warnings, fmt.Sprintf("'%s' isn't on the media server", title))
			continue
		}
		reasons := changedReasons(item.changed)
		job := models.DBSavedItem{MediaItem: *mediaItem, Source: models.SourceApplyAgain}
		for _, asset := range item.assets {
			job.Assets = append(job.Assets, models.QueuedAsset{StandaloneAsset: asset.StandaloneAsset, AutoDownload: asset.AutoDownload,
				ReasonTitle: reasons[models.ImageSpot(asset.ImageFile)]})
		}
		if err := infoError(addToQueue(ctx, job)); err != nil {
			result.Warnings = append(result.Warnings, fmt.Sprintf("'%s': %s", title, err))
			continue
		}
		result.Done += len(item.assets)
	}
	return result, nil
}
