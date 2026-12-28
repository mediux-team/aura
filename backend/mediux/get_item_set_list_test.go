package mediux

import (
	"aura/models"
	"testing"
)

func TestGetItemSetList(t *testing.T) {
	const creator = `"creator":{"username":"maker"}`
	fakeAPI(t, map[string]string{
		"/movies/1":           `{"data":{"id":1,"title":"Movie","collection":{"id":5,"movies":[{"id":1},{"id":2}]}}}`,
		"/movies/1/sets":      `{"data":[{"id":7,"title":"Set #7",` + creator + `,"downloadCount":3}]}`,
		"/collections/5":      `{"data":{"id":5,"title":"Collection","movies":[{"id":1},{"id":2}]}}`,
		"/collections/5/sets": `{"data":[{"id":8,"title":"Set #8",` + creator + `}]}`,
		"/shows/3/sets":       `{"data":[{"id":9,"title":"Show Set",` + creator + `}]}`,
	})

	sets, Err := GetItemSetList(testContext(), models.MediaItem{TMDB_ID: "1", Type: "movie", Title: "Movie", Year: 2026})
	if Err.Message != "" || len(sets) != 2 {
		t.Fatalf("%d sets, error %q, want the movie's and its collection's", len(sets), Err.Message)
	}
	if set := sets[0]; set.ID != "7" || set.Type != "movie" || set.Title != "Movie (2026) Set" || set.Creator != "maker" || set.DownloadCount != 3 || set.Images != nil {
		t.Errorf("movie set = %+v", set)
	}
	if set := sets[1]; set.ID != "8" || set.Type != "collection" || set.Title != "Collection Set" || set.CollectionID != "5" || set.Images != nil {
		t.Errorf("collection set = %+v", set)
	}

	sets, Err = GetItemSetList(testContext(), models.MediaItem{TMDB_ID: "3", Type: "show", Title: "Show"})
	if Err.Message != "" || len(sets) != 1 || sets[0].Type != "show" || sets[0].Title != "Show Set" {
		t.Errorf("show sets = %+v, error %q", sets, Err.Message)
	}

	// A movie MediUX doesn't have has no sets
	if sets, Err := GetItemSetList(testContext(), models.MediaItem{TMDB_ID: "4", Type: "movie"}); Err.Message != "" || len(sets) != 0 {
		t.Errorf("missing movie = %+v, error %q", sets, Err.Message)
	}
}
