package downloadqueue

import (
	"aura/models"
	"testing"
)

func TestValidateItemOneStandaloneImagePerSpot(t *testing.T) {
	season := 2
	asset := func(id, imageType string, seasonNumber *int) models.QueuedAsset {
		return models.QueuedAsset{StandaloneAsset: models.StandaloneAsset{ImageFile: models.ImageFile{ID: id, Type: imageType, SeasonNumber: seasonNumber}}}
	}
	item := models.DBSavedItem{MediaItem: models.MediaItem{Title: "Show", LibraryTitle: "Shows", TMDB_ID: "1", RatingKey: "10"}}

	item.Assets = []models.QueuedAsset{asset("a", "poster", nil), asset("b", "season_poster", &season), asset("c", "backdrop", nil)}
	if err := ValidateItem(item); err != nil {
		t.Errorf("one image for each spot: %v", err)
	}

	// Two posters for the item
	item.Assets = []models.QueuedAsset{asset("a", "poster", nil), asset("b", "poster", nil)}
	if err := ValidateItem(item); err == nil {
		t.Error("two posters should fail")
	}

	// Two posters for season 2
	item.Assets = []models.QueuedAsset{asset("a", "season_poster", &season), asset("b", "season_poster", &season)}
	if err := ValidateItem(item); err == nil {
		t.Error("two season 2 posters should fail")
	}
}
