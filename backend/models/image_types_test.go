package models

import (
	"slices"
	"testing"
)

func TestSelectedTypesHelpers(t *testing.T) {
	logoAndPoster := SelectedTypesFrom([]string{"logo", "poster", "collection_poster"})
	if logoAndPoster != (SelectedTypes{Poster: true, Logo: true}) {
		t.Errorf("SelectedTypesFrom = %+v", logoAndPoster)
	}
	if got := logoAndPoster.Names(); !slices.Equal(got, []string{"poster", "logo"}) {
		t.Errorf("Names = %q", got)
	}
	square := SelectedTypes{}.With("square_art")
	if !square.Has("square_art") || square.Has("logo") || !square.Any() || (SelectedTypes{}).Any() {
		t.Errorf("With/Has/Any = %+v", square)
	}
	if got := logoAndPoster.Or(square); got != (SelectedTypes{Poster: true, Logo: true, SquareArt: true}) {
		t.Errorf("Or = %+v", got)
	}
	if got := logoAndPoster.And(SelectedTypes{Logo: true, Titlecard: true}); got != (SelectedTypes{Logo: true}) {
		t.Errorf("And = %+v", got)
	}
	if slices.Contains(ItemImageTypes, "special_season_poster") || SelectedTypesFrom([]string{"special_season_poster"}).Any() {
		t.Error("specials are season 0 of the season posters, not a type")
	}
	// Every type is set by With and read by Has
	for _, imageType := range ItemImageTypes {
		if !(SelectedTypes{}).With(imageType).Has(imageType) {
			t.Errorf("%s isn't kept", imageType)
		}
	}
}

func TestForSetTypeKeepsTheTitleImages(t *testing.T) {
	all := SelectedTypesFrom(ItemImageTypes)
	want := SelectedTypes{Poster: true, Backdrop: true, Logo: true, SquareArt: true, Thumb: true}
	for _, setType := range []string{"movie", "collection"} {
		if got := all.ForSetType(setType); got != want {
			t.Errorf("%s set = %+v, want %+v", setType, got, want)
		}
	}
	if got := all.ForSetType("show"); got != all {
		t.Errorf("show set = %+v", got)
	}
}

func TestMediaServerTakesImage(t *testing.T) {
	tests := []struct {
		server, imageType string
		want              bool
	}{
		{"Plex", "square_art", true},
		{"Plex", "collection_square_art", true},
		{"Jellyfin", "square_art", false},
		{"Emby", "collection_square_art", false},
		{"Silo", "square_art", false},
		{"Jellyfin", "logo", true},
		{"Silo", "logo", true},
		{"Emby", "collection_logo", true},
		{"Silo", "collection_logo", false},
		{"Silo", "collection_poster", true},
		{"Jellyfin", "titlecard", true},
		{"Plex", "thumb", false},
		{"Silo", "thumb", false},
		{"Jellyfin", "thumb", true},
		{"Emby", "thumb", true},
		{"Plex", "season_backdrop", true},
		{"Jellyfin", "season_backdrop", true},
		{"Silo", "season_backdrop", true},
	}
	for _, tt := range tests {
		if got := MediaServerTakesImage(tt.server, tt.imageType); got != tt.want {
			t.Errorf("MediaServerTakesImage(%s, %s) = %v, want %v", tt.server, tt.imageType, got, tt.want)
		}
	}
}
