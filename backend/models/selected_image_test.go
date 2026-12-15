package models

import (
	"strings"
	"testing"
)

func TestImageIsSelected(t *testing.T) {
	num := func(n int) *int { return &n }
	show := MediaItem{Series: &MediaItemSeries{Seasons: []MediaItemSeason{
		{SeasonNumber: 0, Episodes: []MediaItemEpisode{{EpisodeNumber: 1}}},
		{SeasonNumber: 1, Episodes: []MediaItemEpisode{{EpisodeNumber: 1}, {EpisodeNumber: 2}}},
	}}}
	all := SelectedTypesFrom(ItemImageTypes)

	tests := []struct {
		name     string
		item     MediaItem
		selected SelectedTypes
		image    ImageFile
		want     bool
	}{
		{"poster selected", MediaItem{}, all, ImageFile{Type: "poster"}, true},
		{"poster not selected", MediaItem{}, SelectedTypes{Backdrop: true}, ImageFile{Type: "poster"}, false},
		{"backdrop selected", MediaItem{}, all, ImageFile{Type: "backdrop"}, true},
		{"season poster", show, all, ImageFile{Type: "season_poster", SeasonNumber: num(1)}, true},
		{"season poster not selected", show, SelectedTypes{SeasonBackdrop: true}, ImageFile{Type: "season_poster", SeasonNumber: num(1)}, false},
		{"specials poster is a season poster", show, SelectedTypes{SeasonPoster: true}, ImageFile{Type: "season_poster", SeasonNumber: num(0)}, true},
		{"season backdrop", show, SelectedTypes{SeasonBackdrop: true}, ImageFile{Type: "season_backdrop", SeasonNumber: num(1)}, true},
		{"specials backdrop", show, SelectedTypes{SeasonBackdrop: true}, ImageFile{Type: "season_backdrop", SeasonNumber: num(0)}, true},
		{"season backdrop not selected", show, SelectedTypes{SeasonPoster: true}, ImageFile{Type: "season_backdrop", SeasonNumber: num(1)}, false},
		{"season backdrop the item doesn't have", show, all, ImageFile{Type: "season_backdrop", SeasonNumber: num(5)}, false},
		{"season backdrop on a movie", MediaItem{}, all, ImageFile{Type: "season_backdrop", SeasonNumber: num(1)}, false},
		{"season the item doesn't have", show, all, ImageFile{Type: "season_poster", SeasonNumber: num(5)}, false},
		{"season poster without a season", show, all, ImageFile{Type: "season_poster"}, false},
		{"season poster on a movie", MediaItem{}, all, ImageFile{Type: "season_poster", SeasonNumber: num(1)}, false},
		{"titlecard", show, all, ImageFile{Type: "titlecard", SeasonNumber: num(1), EpisodeNumber: num(2)}, true},
		{"titlecard not selected", show, SelectedTypes{Poster: true}, ImageFile{Type: "titlecard", SeasonNumber: num(1), EpisodeNumber: num(2)}, false},
		{"episode the item doesn't have", show, all, ImageFile{Type: "titlecard", SeasonNumber: num(1), EpisodeNumber: num(9)}, false},
		{"titlecard without numbers matches any episode", show, all, ImageFile{Type: "titlecard"}, true},
		{"logo", MediaItem{}, all, ImageFile{Type: "logo"}, true},
		{"logo not selected", MediaItem{}, SelectedTypes{Poster: true}, ImageFile{Type: "logo"}, false},
		{"square art", show, SelectedTypes{SquareArt: true}, ImageFile{Type: "square_art"}, true},
		{"square art not selected", show, SelectedTypes{Logo: true}, ImageFile{Type: "square_art"}, false},
		{"thumb", MediaItem{}, SelectedTypes{Thumb: true}, ImageFile{Type: "thumb"}, true},
		{"thumb not selected", MediaItem{}, SelectedTypes{Backdrop: true}, ImageFile{Type: "thumb"}, false},
		{"unknown type", show, all, ImageFile{Type: "banner"}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ImageIsSelected(tt.item, tt.selected, tt.image); got != tt.want {
				t.Errorf("ImageIsSelected = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestSortImagesForApply(t *testing.T) {
	num := func(n int) *int { return &n }
	images := []ImageFile{
		{ID: "s2e1", Type: "titlecard", SeasonNumber: num(2), EpisodeNumber: num(1)},
		{ID: "s0", Type: "season_poster", SeasonNumber: num(0)},
		{ID: "s1e2", Type: "titlecard", SeasonNumber: num(1), EpisodeNumber: num(2)},
		{ID: "backdrop", Type: "backdrop"},
		{ID: "s2", Type: "season_poster", SeasonNumber: num(2)},
		{ID: "s1e1", Type: "titlecard", SeasonNumber: num(1), EpisodeNumber: num(1)},
		{ID: "s0e1", Type: "titlecard", SeasonNumber: num(0), EpisodeNumber: num(1)},
		{ID: "s1", Type: "season_poster", SeasonNumber: num(1)},
		{ID: "s1b", Type: "season_backdrop", SeasonNumber: num(1)},
		{ID: "s0b", Type: "season_backdrop", SeasonNumber: num(0)},
		{ID: "thumb", Type: "thumb"},
		{ID: "logo", Type: "logo"},
		{ID: "poster", Type: "poster"},
	}
	want := []string{"poster", "backdrop", "logo", "thumb", "s1", "s1b", "s1e1", "s1e2", "s2", "s2e1", "s0", "s0b", "s0e1"}

	sorted := SortImagesForApply(images)
	var got []string
	for _, image := range sorted {
		got = append(got, image.ID)
	}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("order = %v, want %v", got, want)
	}
	if images[0].ID != "s2e1" {
		t.Error("the images passed in should not be reordered")
	}
}
