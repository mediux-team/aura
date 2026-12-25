package mediaserver

import (
	"aura/models"
	"testing"
)

func TestImagePlace(t *testing.T) {
	number := func(n int) *int { return &n }
	show := models.MediaItem{RatingKey: "show", Series: &models.MediaItemSeries{Seasons: []models.MediaItemSeason{
		{RatingKey: "specials", SeasonNumber: 0},
		{RatingKey: "s1", SeasonNumber: 1, Episodes: []models.MediaItemEpisode{{RatingKey: "s1e1", EpisodeNumber: 1}, {RatingKey: "s1e2", EpisodeNumber: 2}}},
	}}}
	for _, tc := range []struct {
		image             models.ImageFile
		ratingKey, asType string
	}{
		{models.ImageFile{Type: "logo"}, "show", "logo"},
		{models.ImageFile{Type: "season_poster", SeasonNumber: number(0)}, "specials", "poster"},
		{models.ImageFile{Type: "season_backdrop", SeasonNumber: number(1)}, "s1", "backdrop"},
		{models.ImageFile{Type: "titlecard", SeasonNumber: number(1), EpisodeNumber: number(2)}, "s1e2", "thumb"},
		{models.ImageFile{Type: "titlecard", SeasonNumber: number(1), EpisodeNumber: number(3)}, "", ""},
		{models.ImageFile{Type: "season_poster", SeasonNumber: number(2)}, "", ""},
	} {
		if ratingKey, asType := imagePlace(show, tc.image); ratingKey != tc.ratingKey || asType != tc.asType {
			t.Errorf("%s = %q %q, want %q %q", models.ImageSpot(tc.image), ratingKey, asType, tc.ratingKey, tc.asType)
		}
	}
}
