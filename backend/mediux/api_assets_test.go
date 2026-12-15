package mediux

import (
	"aura/models"
	"testing"
)

func asset(id string, set string) string {
	return `{"id":"` + id + `","extension":"jpg","language":null,"width":1000,"height":1500,"fileSize":10,"set":` + set +
		`,"creator":{"id":"c","username":"sharivari"},"createdAt":"2026-12-01T00:00:00.000Z","updatedAt":"2026-12-02T00:00:00.000Z"}`
}

func TestGetStandaloneAssets(t *testing.T) {
	inSet := `{"kind":"showSet","id":5}`
	fakeAPI(t, map[string]string{
		"/config":           testConfig,
		"/shows/100/assets": `{"data":{"posters":[` + asset("p-set", inSet) + `],"backdrops":[],"logos":[],"squareArts":[` + asset("sq", "null") + `],"thumbs":[]}}`,
		"/shows/100": `{"data":{"kind":"show","id":100,"title":"Show","seasons":[
{"id":11,"seasonNumber":1,"episodes":[{"id":1,"episodeNumber":1,"title":"Pilot"}]},
{"id":12,"seasonNumber":2,"episodes":[]}]}}`,
		"/seasons/11/assets": `{"data":{"posters":[` + asset("s1", "null") + `],"backdrops":[],"episodes":[{"id":1,"episodeNumber":1,"titlecards":[` + asset("e1", "null") + `,` + asset("e1-set", inSet) + `]}]}}`,
		"/seasons/12/assets": `{"data":{"posters":[` + asset("s2", "null") + `],"backdrops":[],"episodes":[]}}`,
	})

	assets, Err := GetStandaloneAssets(testContext(), "show", "100", nil)
	if Err.Message != "" {
		t.Fatal(Err.Message)
	}
	byID := map[string]models.StandaloneAsset{}
	for _, a := range assets {
		byID[a.ID] = a
	}
	// Only the images that aren't in a set
	if len(assets) != 4 || byID["p-set"].ID != "" || byID["e1-set"].ID != "" {
		t.Fatalf("assets = %+v, want the square art, both season posters and the titlecard", assets)
	}
	if sq := byID["sq"]; sq.Type != "square_art" || sq.SeasonNumber != nil || sq.Creator != "sharivari" || sq.ItemTMDB_ID != "100" || sq.Created.Day() != 1 || sq.Modified.Day() != 2 {
		t.Errorf("square art = %+v", sq)
	}
	if e1 := byID["e1"]; e1.Type != "titlecard" || *e1.SeasonNumber != 1 || *e1.EpisodeNumber != 1 || e1.Title != "Pilot" {
		t.Errorf("titlecard = %+v", e1)
	}
	if s2 := byID["s2"]; s2.Type != "season_poster" || *s2.SeasonNumber != 2 {
		t.Errorf("season 2 poster = %+v", s2)
	}

	// Only the seasons asked for
	assets, _ = GetStandaloneAssets(testContext(), "show", "100", map[int]bool{2: true})
	if len(assets) != 2 || assets[1].ID != "s2" {
		t.Errorf("assets = %+v, want the square art and season 2's poster", assets)
	}
}

func TestGetAsset(t *testing.T) {
	fakeAPI(t, map[string]string{
		"/config":      testConfig,
		"/assets/live": `{"data":{"slot":"poster","entity":{"kind":"season","id":12},` + asset("live", "null")[1:] + `}`,
	})
	two := 2
	saved := models.ImageFile{ID: "live", Type: "season_poster", SeasonNumber: &two, ItemTMDB_ID: "100"}
	latest, found, Err := GetAsset(testContext(), saved)
	if Err.Message != "" || !found {
		t.Fatalf("found = %v, %q", found, Err.Message)
	}
	if latest.Type != "season_poster" || *latest.SeasonNumber != 2 || latest.Modified.Day() != 2 || latest.Creator != "sharivari" || latest.Extension != "jpg" {
		t.Errorf("latest = %+v", latest)
	}

	// Replaced or removed on MediUX
	saved.ID = "gone"
	if _, found, Err := GetAsset(testContext(), saved); found || Err.Message != "" {
		t.Errorf("found = %v, %q, want not found without an error", found, Err.Message)
	}
}
