package ej

import (
	"aura/config"
	"aura/models"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestGetImageIDs(t *testing.T) {
	asked := []string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.Path+"?"+r.URL.Query().Get("Ids"))
		_, _ = w.Write([]byte(`{"Items":[
			{"Id":"show","ImageTags":{"Primary":"poster","Logo":"logo"},"BackdropImageTags":["first","second"]},
			{"Id":"season","ImageTags":{"Primary":"season 1"},"BackdropImageTags":[]},
			{"Id":"episode","ImageTags":{"Primary":"episode 2"}}
		]}`))
	}))
	defer server.Close()

	e := &EJ{Config: config.Config_MediaServer{Type: "Jellyfin", URL: server.URL}}
	show := models.MediaItem{Type: "show", RatingKey: "show", Series: &models.MediaItemSeries{Seasons: []models.MediaItemSeason{
		{SeasonNumber: 1, RatingKey: "season", Episodes: []models.MediaItemEpisode{{SeasonNumber: 1, EpisodeNumber: 2, RatingKey: "episode"}}},
	}}}
	want := []struct {
		image models.ImageFile
		id    string
	}{
		{models.ImageFile{Type: "poster"}, "poster"},
		{models.ImageFile{Type: "backdrop"}, "first"},
		{models.ImageFile{Type: "logo"}, "logo"},
		{models.ImageFile{Type: "thumb"}, ""},
		{models.ImageFile{Type: "season_poster", SeasonNumber: num(1)}, "season 1"},
		{models.ImageFile{Type: "season_backdrop", SeasonNumber: num(1)}, ""},
		{models.ImageFile{Type: "titlecard", SeasonNumber: num(1), EpisodeNumber: num(2)}, "episode 2"},
		{models.ImageFile{Type: "titlecard", SeasonNumber: num(1), EpisodeNumber: num(9)}, ""},
	}
	images := []models.ImageFile{}
	for _, w := range want {
		images = append(images, w.image)
	}
	ids, Err := e.GetImageIDs(testContext(), show, images)
	if Err.Message != "" {
		t.Fatal(Err.Message)
	}
	for _, w := range want {
		if id := ids[models.ImageSpot(w.image)].ID; id != w.id {
			t.Errorf("%s = %q, want %q", models.ImageSpot(w.image), id, w.id)
		}
	}
	if len(asked) != 1 || asked[0] != "/Items?show,season,episode" {
		t.Errorf("asked = %q, want one request for all of them", asked)
	}
}
