package savedsets

import (
	"aura/database"
	"aura/logging"
	"aura/models"
	"context"
	"testing"
	"time"
)

func changedImage(tmdbID, imageType, server string, standalone bool) database.ItemChangedImage {
	return database.ItemChangedImage{TMDB_ID: tmdbID, LibraryTitle: "Movies", Standalone: standalone,
		ChangedImage: models.ChangedImage{Type: imageType, ServerID: server, ServerName: server}}
}

// setupChanged has the changed images, and returns the jobs queued and the images kept
func setupChanged(t *testing.T, changed ...database.ItemChangedImage) (jobs *[]models.DBSavedItem, kept *[]database.ItemChangedImage) {
	t.Helper()
	setupBulk(t)
	previousList, previousKeep, previousAssets, previousItem := listChangedImages, keepChangedImages, listSavedAssets, getMediaItem
	t.Cleanup(func() {
		listChangedImages, keepChangedImages, listSavedAssets, getMediaItem = previousList, previousKeep, previousAssets, previousItem
	})
	jobs, kept = &[]models.DBSavedItem{}, &[]database.ItemChangedImage{}
	listChangedImages = func(context.Context) ([]database.ItemChangedImage, logging.LogErrorInfo) {
		return changed, logging.LogErrorInfo{}
	}
	keepChangedImages = func(_ context.Context, images []database.ItemChangedImage) logging.LogErrorInfo {
		*kept = append(*kept, images...)
		return logging.LogErrorInfo{}
	}
	addToQueue = func(_ context.Context, item models.DBSavedItem) logging.LogErrorInfo {
		*jobs = append(*jobs, item)
		return logging.LogErrorInfo{}
	}
	return jobs, kept
}

func TestApplyAgainQueuesOnlyTheChangedImages(t *testing.T) {
	jobs, kept := setupChanged(t, changedImage("1", "poster", "Plex", false), changedImage("1", "poster", "Emby", false), changedImage("1", "logo", "Plex", true))
	now := time.Now()
	set := func(id string, downloaded time.Time, types models.SelectedTypes) models.DBPosterSetDetail {
		return models.DBPosterSetDetail{
			PosterSet:      models.PosterSet{BaseSetInfo: models.BaseSetInfo{ID: id}, Images: []models.ImageFile{{ID: id + " poster", Type: "poster"}, {ID: id + " backdrop", Type: "backdrop"}}},
			LastDownloaded: downloaded, SelectedTypes: types, AutoDownload: true, NoAutoUpgrade: true,
		}
	}
	both := models.SelectedTypes{Poster: true, Backdrop: true}
	getSavedSets = func(context.Context, models.DBFilter) (database.PagedSavedItems, logging.LogErrorInfo) {
		first := savedItem("1")
		// The newest set with the poster selected has the poster
		first.PosterSets = []models.DBPosterSetDetail{set("new", now, both), set("old", now.Add(-time.Hour), both), set("newest", now.Add(time.Hour), models.SelectedTypes{Backdrop: true})}
		return database.PagedSavedItems{Items: []models.DBSavedItem{first, savedItem("2")}}, logging.LogErrorInfo{}
	}
	items := []Item{{TMDB_ID: "1", LibraryTitle: "Movies"}, {TMDB_ID: "2", LibraryTitle: "Movies"}}

	task := runAndWait(t, ActionApplyAgain, items)
	result, _ := task.Result.(BulkResult)
	if task.Failed != 0 || result.Done != 1 || result.Skipped != 1 {
		t.Errorf("task = %+v, result = %+v", task, result)
	}
	if len(*jobs) != 1 || len((*jobs)[0].PosterSets) != 1 || (*jobs)[0].Source != models.SourceApplyAgain {
		t.Fatalf("jobs = %+v, want one with one set", *jobs)
	}
	queued := (*jobs)[0].PosterSets[0]
	if queued.ID != "new" || len(queued.Images) != 2 || queued.SelectedTypes != both || !queued.AutoDownload || !queued.NoAutoUpgrade {
		t.Errorf("set = %+v, want it as it's saved", queued)
	}
	if len(queued.OnlyImages) != 1 || queued.OnlyImages[0].ID != "new poster" || queued.OnlyImages[0].ReasonTitle != "Changed on Plex and Emby" {
		t.Errorf("only images = %+v, want the poster", queued.OnlyImages)
	}

	task = runAndWait(t, ActionKeepCurrent, items)
	result, _ = task.Result.(BulkResult)
	if result.Done != 1 || result.Skipped != 1 || len(*kept) != 2 || len(*jobs) != 1 {
		t.Errorf("result = %+v, kept = %+v", result, *kept)
	}
}

func TestChangedAssets(t *testing.T) {
	jobs, kept := setupChanged(t, changedImage("1", "poster", "Plex", true), changedImage("1", "backdrop", "Plex", false), changedImage("3", "poster", "Emby", true))
	asset := func(row int64, tmdbID, imageType string) models.SavedAsset {
		return models.SavedAsset{RowID: row, TMDB_ID: tmdbID, LibraryTitle: "Movies", ItemTitle: "Movie " + tmdbID, AutoDownload: true,
			StandaloneAsset: models.StandaloneAsset{ImageFile: models.ImageFile{ID: imageType, Type: imageType}}}
	}
	listSavedAssets = func(context.Context, database.SavedAssetsFilter) ([]models.SavedAsset, logging.LogErrorInfo) {
		return []models.SavedAsset{asset(1, "1", "poster"), asset(2, "1", "logo"), asset(3, "3", "poster")}, logging.LogErrorInfo{}
	}
	// Movie 3 is gone from the media server
	getMediaItem = func(asset models.SavedAsset) (*models.MediaItem, bool) {
		return &models.MediaItem{TMDB_ID: asset.TMDB_ID}, asset.TMDB_ID != "3"
	}

	result, err := ChangedAssets(context.Background(), ActionApplyAgain, []int64{1, 2, 3})
	if err != nil || result.Done != 1 || len(result.Warnings) != 1 {
		t.Errorf("result = %+v, %v", result, err)
	}
	if len(*jobs) != 1 || len((*jobs)[0].Assets) != 1 || len((*jobs)[0].PosterSets) != 0 || (*jobs)[0].Source != models.SourceApplyAgain {
		t.Fatalf("jobs = %+v, want one standalone image", *jobs)
	}
	if queued := (*jobs)[0].Assets[0]; queued.ID != "poster" || !queued.AutoDownload || queued.ReasonTitle != "Changed on Plex" {
		t.Errorf("queued = %+v", queued)
	}

	if result, err = ChangedAssets(context.Background(), ActionKeepCurrent, []int64{1, 2}); err != nil || result.Done != 1 || len(*kept) != 1 {
		t.Errorf("result = %+v, %v, kept = %+v", result, err, *kept)
	}
	if _, err = ChangedAssets(context.Background(), ActionDelete, []int64{1}); err == nil {
		t.Error("an unknown action should be refused")
	}
}
