package tofa

import (
	"aura/models"
	"testing"
)

func TestImagePathInMedia(t *testing.T) {
	media := TofaMedia{PosterPath: "poster", BackdropPath: "backdrop", LogoPath: "logo", Seasons: []TofaSeason{
		{SeasonNumber: 1, PosterPath: "season 1", Episodes: []TofaEpisode{{EpisodeNumber: 2, StillPath: "episode 2"}}},
	}}
	for _, tt := range []struct {
		image models.ImageFile
		want  string
	}{
		{models.ImageFile{Type: "poster"}, "poster"},
		{models.ImageFile{Type: "backdrop"}, "backdrop"},
		{models.ImageFile{Type: "logo"}, "logo"},
		{models.ImageFile{Type: "season_poster", SeasonNumber: intPtr(1)}, "season 1"},
		{models.ImageFile{Type: "season_poster", SeasonNumber: intPtr(2)}, ""},
		{models.ImageFile{Type: "titlecard", SeasonNumber: intPtr(1), EpisodeNumber: intPtr(2)}, "episode 2"},
		{models.ImageFile{Type: "titlecard", SeasonNumber: intPtr(1), EpisodeNumber: intPtr(3)}, ""},
		{models.ImageFile{Type: "square_art"}, ""},
	} {
		if got := imagePathInMedia(media, tt.image); got != tt.want {
			t.Errorf("%s = %q, want %q", models.ImageSpot(tt.image), got, tt.want)
		}
	}
}
