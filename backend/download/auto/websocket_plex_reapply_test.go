package autodownload

import (
	"aura/models"
	"testing"
)

// A Plex refresh of a movie or show applies the title images Plex takes again, and a season's refresh its poster and backdrop
func TestShouldReApplyImage(t *testing.T) {
	item := func(itemType string) PlexRefreshedItem {
		return PlexRefreshedItem{MediaItem: models.MediaItem{RatingKey: "1", LibraryTitle: "Movies"}, ItemType: itemType}
	}
	season := 1
	for _, itemType := range []string{"movie", "show"} {
		for _, imageType := range []string{"poster", "backdrop", "logo", "square_art"} {
			if !shouldReApplyImage(item(itemType), models.ImageFile{Type: imageType}) {
				t.Errorf("a %s refresh should apply its %s again", itemType, imageType)
			}
		}
		if shouldReApplyImage(item(itemType), models.ImageFile{Type: "season_poster", SeasonNumber: &season}) {
			t.Errorf("a %s refresh shouldn't apply a season poster", itemType)
		}
		// Plex has no thumb
		if shouldReApplyImage(item(itemType), models.ImageFile{Type: "thumb"}) {
			t.Errorf("a %s refresh shouldn't apply a thumb", itemType)
		}
	}

	// A season's refresh, with the season number from the item's own season
	refreshed := PlexRefreshedItem{
		MediaItem:     models.MediaItem{RatingKey: "1", LibraryTitle: "Series", Series: &models.MediaItemSeries{Seasons: []models.MediaItemSeason{{RatingKey: "10", SeasonNumber: 1}}}},
		ItemType:      "season",
		ItemRatingKey: "10",
	}
	other := 2
	for _, tc := range []struct {
		image models.ImageFile
		want  bool
	}{
		{models.ImageFile{Type: "season_poster", SeasonNumber: &season}, true},
		{models.ImageFile{Type: "season_backdrop", SeasonNumber: &season}, true},
		{models.ImageFile{Type: "season_backdrop", SeasonNumber: &other}, false},
		{models.ImageFile{Type: "poster"}, false},
	} {
		if got := shouldReApplyImage(refreshed, tc.image); got != tc.want {
			t.Errorf("season refresh with %s %+v = %v, want %v", tc.image.Type, tc.image.SeasonNumber, got, tc.want)
		}
	}
	if shouldReApplyImage(PlexRefreshedItem{ItemType: "movie"}, models.ImageFile{Type: "logo"}) {
		t.Error("an item without a rating key shouldn't apply anything")
	}
}
