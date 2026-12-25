package plex

import (
	"aura/config"
	"aura/logging"
	"aura/mediaserver/localimage"
	"aura/models"
	"context"
	"net/http"
	"net/http/httptest"
	"path"
	"strings"
	"testing"
	"time"
)

func pictureID(file string) string {
	end := file[max(len(file)-localimage.PictureEndSize, 0):]
	return localimage.PictureID([]byte(end), int64(len(file)))
}

func TestGetImageIDs(t *testing.T) {
	const sha = "694d9d00aabbccddeeff00112233445566778899"
	images := map[string]string{
		"/library/metadata/1/posters":    `{"ratingKey":"upload://posters/old","selected":false},{"ratingKey":"upload://posters/` + sha + `","selected":true}`,
		"/library/metadata/1/arts":       `{"ratingKey":"metadata://art/local","selected":true,"provider":"local"}`,
		"/library/metadata/1/clearLogos": `{"ratingKey":"upload://clearLogos/old","selected":false}`,
		"/library/metadata/12/posters":   `{"ratingKey":"upload://posters/season","selected":true}`,
		"/library/metadata/123/posters":  `{"ratingKey":"upload://posters/episode","selected":true}`,
	}
	files := map[string]string{
		"/library/metadata/1/thumb":   strings.Repeat("poster", 1000),
		"/library/metadata/1/art":     "backdrop",
		"/library/metadata/12/thumb":  "season",
		"/library/metadata/123/thumb": "episode",
	}
	down := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if down || r.Method != http.MethodGet {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		if file, ok := files[path.Dir(r.URL.Path)]; ok {
			http.ServeContent(w, r, "", time.Time{}, strings.NewReader(file))
			return
		}
		if _, ok := images[r.URL.Path]; !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write([]byte(`{"MediaContainer":{"Metadata":[` + images[r.URL.Path] + `]}}`))
	}))
	defer server.Close()
	ctx, _ := logging.CreateLoggingContext(context.Background(), "test")

	p := &Plex{Config: config.Config_MediaServer{Type: "Plex", URL: server.URL}}
	show := models.MediaItem{Type: "show", RatingKey: "1", Series: &models.MediaItemSeries{Seasons: []models.MediaItemSeason{
		{SeasonNumber: 2, RatingKey: "12", Episodes: []models.MediaItemEpisode{{SeasonNumber: 2, EpisodeNumber: 3, RatingKey: "123"}}},
	}}}
	two, three, nine := 2, 3, 9
	poster := models.ImageFile{Type: "poster"}
	backdrop := models.ImageFile{Type: "backdrop"}
	season := models.ImageFile{Type: "season_poster", SeasonNumber: &two}
	titlecard := models.ImageFile{Type: "titlecard", SeasonNumber: &two, EpisodeNumber: &three}
	logo := models.ImageFile{Type: "logo"}
	missingSeason := models.ImageFile{Type: "season_poster", SeasonNumber: &nine}

	ids, Err := p.GetImageIDs(ctx, show, []models.ImageFile{poster, backdrop, season, titlecard, logo, missingSeason})
	if Err.Message != "" {
		t.Fatal(Err.Message)
	}
	want := map[string]models.ServerImage{
		models.ImageSpot(poster):    {ID: pictureID(files["/library/metadata/1/thumb"]), PictureHash: sha},
		models.ImageSpot(backdrop):  {ID: pictureID("backdrop")}, // Not an upload, so its hash isn't known
		models.ImageSpot(season):    {ID: pictureID("season")},
		models.ImageSpot(titlecard): {ID: pictureID("episode")},
	}
	if len(ids) != len(want) {
		t.Errorf("ids = %+v, want %+v", ids, want)
	}
	for spot, image := range want {
		if ids[spot] != image {
			t.Errorf("%s = %+v, want %+v", spot, ids[spot], image)
		}
	}

	// The copy aura saved next to the media is the same picture
	files["/library/metadata/1/thumb"] += "\naura:20261224T093000.000000000Z:0a1b2c3d4e5f"
	if again, _, _ := p.GetSelectedImage(ctx, "1", "poster"); again.ID != ids[models.ImageSpot(poster)].ID {
		t.Errorf("the ID with aura's tag = %s, want %s", again.ID, ids[models.ImageSpot(poster)].ID)
	}
	if file, Err := p.GetImageFile(ctx, "1", "poster", ""); Err.Message != "" || string(file) != files["/library/metadata/1/thumb"] {
		t.Errorf("file = %d bytes, error = %q, want the whole file", len(file), Err.Message)
	}

	down = true
	if ids, Err := p.GetImageIDs(ctx, show, []models.ImageFile{poster}); Err.Message == "" || len(ids) != 0 {
		t.Errorf("ids = %+v, error = %q, want an error", ids, Err.Message)
	}
}
