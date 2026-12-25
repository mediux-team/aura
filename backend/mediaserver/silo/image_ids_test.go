package silo

import (
	"aura/config"
	"aura/models"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestGetImageIDs(t *testing.T) {
	requests := map[string]int{}
	responses := map[string]string{
		"/api/v2/libraries":                                  `{"items":[{"id":"3","name":"Series","type":"series","enabled":true}]}`,
		"/api/v2/admin/plugins/installations":                `{"items":[]}`,
		"/api/v2/libraries/3/providers":                      `{"levels":[]}`,
		"/api/v2/catalog/items/series-1":                     `{"content_id":"series-1","type":"series","poster_thumbhash":"poster","backdrop_thumbhash":"backdrop"}`,
		"/api/v2/admin/items/series-1/images":                `{"items":[],"current":{"logo_url":"local/series/series-1/abc/logo/original.6a48.webp"}}`,
		"/api/v2/admin/items/season-2/images":                `{"items":[],"current":{"backdrop_url":"tmdb/series/1/season/2/backdrop/original.77aa.webp"}}`,
		"/api/v2/catalog/series/series-1/seasons":            `{"items":[{"season_number":1},{"season_number":2,"poster_thumbhash":"season 2"}]}`,
		"/api/v2/catalog/series/series-1/seasons/2/episodes": `{"items":[{"season_number":2,"episode_number":3,"still_thumbhash":"episode 3","still_is_episode_still":true},{"season_number":2,"episode_number":4,"still_thumbhash":"show","still_is_episode_still":false}]}`,
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests[r.URL.Path]++
		body, ok := responses[r.URL.Path]
		if !ok || r.Method != http.MethodGet {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write([]byte(body))
	}))
	defer server.Close()

	s := &Silo{Config: config.Config_MediaServer{Type: "Silo", URL: server.URL, UserID: "profile"}}
	show := models.MediaItem{Type: "show", RatingKey: "series-1", LibraryTitle: "Series", Series: &models.MediaItemSeries{Seasons: []models.MediaItemSeason{{SeasonNumber: 2, RatingKey: "season-2"}}}}
	one, two, three, four := 1, 2, 3, 4
	want := []struct {
		image models.ImageFile
		id    string
	}{
		{models.ImageFile{Type: "poster"}, "poster"},
		{models.ImageFile{Type: "backdrop"}, "backdrop"},
		{models.ImageFile{Type: "logo"}, "6a48"},
		{models.ImageFile{Type: "season_backdrop", SeasonNumber: &two}, "77aa"},
		{models.ImageFile{Type: "season_poster", SeasonNumber: &two}, "season 2"},
		{models.ImageFile{Type: "titlecard", SeasonNumber: &two, EpisodeNumber: &three}, "episode 3"},
		// No poster, and the show's image instead of an episode's
		{models.ImageFile{Type: "season_poster", SeasonNumber: &one}, ""},
		{models.ImageFile{Type: "titlecard", SeasonNumber: &two, EpisodeNumber: &four}, ""},
	}
	images := []models.ImageFile{}
	for _, w := range want {
		images = append(images, w.image)
	}
	ids, Err := s.GetImageIDs(testContext(), show, images)
	if Err.Message != "" {
		t.Fatal(Err.Message)
	}
	for _, w := range want {
		if id := ids[models.ImageSpot(w.image)].ID; id != w.id {
			t.Errorf("%s = %q, want %q", models.ImageSpot(w.image), id, w.id)
		}
	}
	if len(ids) != 6 {
		t.Errorf("ids = %+v, want 6", ids)
	}
	// Images in the same response are requested once
	for path, n := range requests {
		if n != 1 {
			t.Errorf("%s was requested %d times, want 1", path, n)
		}
	}
}

func TestGetImageIDsWithTheAuraPlugin(t *testing.T) {
	_, s := newFakeSiloAuraPlugin(t, nil)
	ids, Err := s.GetImageIDs(testContext(), models.MediaItem{Type: "movie", RatingKey: "movie-1", LibraryTitle: "Movies"}, []models.ImageFile{{Type: "poster"}})
	if Err.Message != "" || len(ids) != 0 {
		t.Errorf("ids = %+v, error = %q, want none as Silo gets the image later", ids, Err.Message)
	}
}
