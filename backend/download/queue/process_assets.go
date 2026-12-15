package downloadqueue

import (
	"aura/config"
	"aura/database"
	"aura/logging"
	"aura/mediaserver"
	"aura/models"
	"aura/utils"
	"context"
	"fmt"
	"slices"
	"time"
)

// savedAssetsFor is the item's saved standalone images
var savedAssetsFor = func(ctx context.Context, item models.MediaItem) ([]models.SavedAsset, logging.LogErrorInfo) {
	edition := item.Edition
	return database.ListSavedAssets(ctx, database.SavedAssetsFilter{TMDB_ID: item.TMDB_ID, LibraryTitle: item.LibraryTitle, Edition: &edition})
}

// setImagesPlan is what a job downloads from its sets, with the spots its saved standalone images own
type setImagesPlan struct {
	images   [][]models.ImageFile // Each set's images to download
	assets   []models.QueuedAsset // Saved standalone images applied again in place of a set's image
	replaced map[string]int64     // Saved standalone images a set's image replaces once it's applied, their row by spot
}

// planSetImages is each set's images to download. A saved standalone image owns its spot: a set picked in the
// Download Window or in Silo replaces it, unless the job keeps it. When a job applies a saved image again, like after
// a media server change, the standalone image is applied again instead. A set's image that only changed on MediUX,
// or a set from an upgrade or a favorite creator, leaves the spot alone.
func planSetImages(queueItem models.DBSavedItem, saved []models.SavedAsset) setImagesPlan {
	spots := models.AssetSpots(saved)
	source := models.DownloadSource(queueItem.Source)
	fromWindow := source == models.SourceDownloadWindow || (source == models.SourceSiloPlugin && !siloRefresh(queueItem))
	plan := setImagesPlan{images: make([][]models.ImageFile, len(queueItem.PosterSets)), replaced: map[string]int64{}}
	queuedAssets := map[string]bool{}
	for _, asset := range queueItem.Assets {
		queuedAssets[models.ImageSpot(asset.ImageFile)] = true
	}

	for i, posterSet := range queueItem.PosterSets {
		plan.images[i] = []models.ImageFile{}
		if posterSet.ID == "" || posterSet.Type == "" || posterSet.Title == "" {
			continue
		}
		for _, image := range models.SortImagesForApply(posterSet.Images) {
			if !models.IsKnownImageType(image.Type) || !models.ImageIsSelected(queueItem.MediaItem, posterSet.SelectedTypes, image) || !posterSet.Downloads(image) {
				continue
			}
			spot := models.ImageSpot(image)
			owner, owned := spots[spot]
			// The job's own standalone image for the spot wins
			if queuedAssets[spot] {
				continue
			}
			switch {
			case !owned || owner.Removed:
				plan.images[i] = append(plan.images[i], image)
			case fromWindow && !queueItem.KeepAssets:
				plan.images[i] = append(plan.images[i], image)
				plan.replaced[spot] = owner.RowID
			case fromWindow:
			default:
				queued, ok := posterSet.QueuedImage(image)
				if !ok || queued.ReasonTitle == "" || queued.SetChange {
					continue
				}
				queuedAssets[spot] = true
				plan.assets = append(plan.assets, models.QueuedAsset{
					StandaloneAsset: owner.StandaloneAsset,
					AutoDownload:    owner.AutoDownload,
					ReasonTitle:     queued.ReasonTitle,
					Reason:          queued.Reason,
				})
			}
		}
	}
	return plan
}

// siloRefresh is whether Silo picked the sets on a refresh, not you in its image picker
func siloRefresh(queueItem models.DBSavedItem) bool {
	return slices.ContainsFunc(queueItem.PosterSets, func(set models.DBPosterSetDetail) bool { return set.SiloPick != nil && set.SiloPick.Refresh })
}

// assetGroups is the standalone images by creator, each applied and reported like a set
func assetGroups(assets []models.QueuedAsset) [][]models.QueuedAsset {
	groups := [][]models.QueuedAsset{}
	byCreator := map[string]int{}
	for _, asset := range assets {
		i, ok := byCreator[asset.Creator]
		if !ok {
			i = len(groups)
			byCreator[asset.Creator] = i
			groups = append(groups, nil)
		}
		groups[i] = append(groups[i], asset)
	}
	return groups
}

// assetSet is a creator's standalone images as a set without an ID, for the notification and statistics
func assetSet(item models.MediaItem, assets []models.QueuedAsset) models.DBPosterSetDetail {
	set := models.DBPosterSetDetail{
		PosterSet: models.PosterSet{BaseSetInfo: models.BaseSetInfo{Title: "Standalone images", Type: item.Type}},
	}
	for _, asset := range assets {
		set.Creator = asset.Creator
		set.Images = append(set.Images, asset.ImageFile)
		set.SelectedTypes = set.SelectedTypes.With(asset.Type)
		if asset.ReasonTitle != "" {
			set.OnlyImages = append(set.OnlyImages, models.QueuedImage{ID: asset.ID, Type: asset.Type, ReasonTitle: asset.ReasonTitle, Reason: asset.Reason})
		}
	}
	// A reason for some images lists them all
	if len(set.OnlyImages) > 0 && len(set.OnlyImages) < len(set.Images) {
		for _, image := range set.Images {
			if _, ok := set.QueuedImage(image); !ok {
				set.OnlyImages = append(set.OnlyImages, models.QueuedImage{ID: image.ID, Type: image.Type})
			}
		}
	}
	return set
}

// assetResult is what applying a creator's standalone images did
type assetResult struct {
	applied, failed []models.ImageFile
	errors          []string
	posterApplied   bool
	stopped         bool
}

// applyAssets applies a creator's standalone images and saves each one that applied for its spot
func applyAssets(ctx, stop context.Context, queueItem *models.DBSavedItem, assets []models.QueuedAsset, progress *jobProgress, itemPoster, itemBackdrop string) (result assetResult) {
	images := make([]models.ImageFile, 0, len(assets))
	for _, asset := range assets {
		images = append(images, asset.ImageFile)
	}
	byID := map[string]models.QueuedAsset{}
	for _, asset := range assets {
		byID[asset.ID] = asset
	}

	onUpdate := func(update mediaserver.ImageUpdate) {
		progress.update(update)
		if update.Finished && !update.Failed {
			if Err := database.SaveAsset(ctx, queueItem.MediaItem, byID[update.Image.ID], time.Now()); Err.Message != "" {
				logging.Event(ctx, logging.LevelWarn, "Failed to save the standalone image", map[string]any{"asset_id": update.Image.ID, "error": Err.Message})
			}
		}
	}
	apply := mediaserver.ApplyImages
	if queueItem.Source == models.SourcePlexRefresh {
		apply = mediaserver.ApplyImagesToMainMediaServer
	}
	results, updatedItem := apply(ctx, stop, queueItem.MediaItem, images, onUpdate)
	queueItem.MediaItem = updatedItem

	set := assetSet(queueItem.MediaItem, assets)
	event := models.NewDownloadEvent(queueItem.MediaItem, set.PosterSet, queueItem.Source, downloadKind(queueItem.Source))
	reasons := []string{}
	for _, r := range results {
		if r.Stopped {
			result.stopped = true
			continue
		}
		if r.Err.Message != "" {
			result.errors = append(result.errors, fmt.Sprintf("%s: %s", utils.GetFileDownloadName(queueItem.MediaItem.Title, r.Image), r.Err.Message))
			result.failed = append(result.failed, r.Image)
			reasons = append(reasons, r.Err.Message)
		} else {
			result.applied = append(result.applied, r.Image)
		}
		event.AddImage(r.Image, r.Err.Message == "")
	}
	database.RecordDownloadEvent(ctx, event)
	if config.AppliesImages() {
		recordApplied(queueItem.MediaItem, result.applied, time.Now())
	}
	result.posterApplied = appliedItemPoster(queueItem.MediaItem, result.applied)
	if result.stopped {
		return result
	}

	outcome := setOutcome(ctx, queueItem.MediaItem, set, result.applied, result.failed, result.errors, nil)
	outcome.FailedReasons = reasons
	SendNotification(ctx, outcome, queueItem.MediaItem, set, itemPoster, itemBackdrop, queueItem.Source, queueItem.Retry)
	return result
}

// deleteReplacedAssets removes the saved standalone images a set's applied image replaced
func deleteReplacedAssets(ctx context.Context, replaced map[string]int64, applied []models.ImageFile) logging.LogErrorInfo {
	rows := []int64{}
	for _, image := range applied {
		if row, ok := replaced[models.ImageSpot(image)]; ok && !slices.Contains(rows, row) {
			rows = append(rows, row)
		}
	}
	return database.DeleteSavedAssets(ctx, rows)
}
