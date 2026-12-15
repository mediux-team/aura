package autodownload

import (
	"aura/logging"
	"aura/models"
	"context"
	"testing"
	"time"
)

func TestCheckItemAssets(t *testing.T) {
	oldGet, oldList, oldMark := getAsset, getStandaloneAssets, markSavedAssetGone
	t.Cleanup(func() { getAsset, getStandaloneAssets, markSavedAssetGone = oldGet, oldList, oldMark })

	day := func(d int) time.Time { return time.Date(2026, 12, d, 0, 0, 0, 0, time.UTC) }
	two := 2
	saved := func(row int64, id string, modified time.Time) models.SavedAsset {
		return models.SavedAsset{RowID: row, AutoDownload: true, StandaloneAsset: models.StandaloneAsset{
			ImageFile: models.ImageFile{ID: id, Type: "season_poster", SeasonNumber: &two, Modified: modified, ItemTMDB_ID: "1"},
			Creator:   "sharivari", Created: day(1)}}
	}
	onMediux := map[string]models.StandaloneAsset{
		"updated":   {ImageFile: models.ImageFile{ID: "updated", Type: "season_poster", SeasonNumber: &two, Modified: day(5)}, Creator: "sharivari"},
		"unchanged": {ImageFile: models.ImageFile{ID: "unchanged", Type: "season_poster", SeasonNumber: &two, Modified: day(1)}, Creator: "sharivari"},
	}
	getAsset = func(_ context.Context, image models.ImageFile) (models.StandaloneAsset, bool, logging.LogErrorInfo) {
		asset, ok := onMediux[image.ID]
		return asset, ok, logging.LogErrorInfo{}
	}
	// The show's standalone images: sharivari replaced season 2's poster, another creator uploaded one too
	titleAssets := []models.StandaloneAsset{
		{ImageFile: models.ImageFile{ID: "new", Type: "season_poster", SeasonNumber: &two}, Creator: "sharivari", Created: day(3)},
		{ImageFile: models.ImageFile{ID: "other", Type: "season_poster", SeasonNumber: &two}, Creator: "willtong93", Created: day(4)},
	}
	var askedSeasons map[int]bool
	getStandaloneAssets = func(_ context.Context, _, _ string, seasons map[int]bool) ([]models.StandaloneAsset, logging.LogErrorInfo) {
		askedSeasons = seasons
		return titleAssets, logging.LogErrorInfo{}
	}
	marked := []int64{}
	markSavedAssetGone = func(_ context.Context, row int64) logging.LogErrorInfo {
		marked = append(marked, row)
		return logging.LogErrorInfo{}
	}
	item := models.MediaItem{TMDB_ID: "1", Type: "show"}

	// Updated on MediUX, unchanged, and replaced by the same creator
	updates, gone := checkItemAssets(context.Background(), item, []models.SavedAsset{
		saved(1, "updated", day(1)), saved(2, "unchanged", day(1)), saved(3, "replaced", day(1)),
	})
	if len(updates) != 2 || gone != 0 || len(marked) != 0 {
		t.Fatalf("updates = %+v, gone = %d, want the updated and the replaced image", updates, gone)
	}
	if updates[0].ID != "updated" || updates[0].ReasonTitle != "Image Updated" || !updates[0].AutoDownload {
		t.Errorf("update = %+v, want the updated image", updates[0])
	}
	if updates[1].ID != "new" || updates[1].ReasonTitle != "Replaced on MediUX" || updates[1].SeasonNumber == nil || *updates[1].SeasonNumber != 2 {
		t.Errorf("update = %+v, want sharivari's new season 2 poster", updates[1])
	}
	if len(askedSeasons) != 1 || !askedSeasons[2] {
		t.Errorf("seasons asked = %v, want only season 2", askedSeasons)
	}

	// Two newer images from the creator: it isn't known which replaced it, so it's marked removed
	titleAssets = append(titleAssets, models.StandaloneAsset{ImageFile: models.ImageFile{ID: "newer", Type: "season_poster", SeasonNumber: &two}, Creator: "sharivari", Created: day(4)})
	updates, gone = checkItemAssets(context.Background(), item, []models.SavedAsset{saved(4, "replaced", day(1))})
	if len(updates) != 0 || gone != 1 || len(marked) != 1 || marked[0] != 4 {
		t.Errorf("updates = %+v, gone = %d, marked = %v, want it marked removed", updates, gone, marked)
	}

	// Already marked removed isn't looked for again
	removed := saved(5, "replaced", day(1))
	removed.Removed = true
	if updates, gone = checkItemAssets(context.Background(), item, []models.SavedAsset{removed}); len(updates) != 0 || gone != 0 || len(marked) != 1 {
		t.Errorf("updates = %+v, gone = %d, want nothing for an image already removed", updates, gone)
	}
}
