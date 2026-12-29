package routes_search

import (
	"aura/cache"
	"aura/models"
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"testing"
)

func TestSearchIgnoresAccents(t *testing.T) {
	previous := cache.LibraryStore
	cache.LibraryStore = cache.Cache_NewLibraryCache()
	t.Cleanup(func() { cache.LibraryStore = previous })
	cache.LibraryStore.UpdateSection(&models.LibrarySection{
		LibrarySectionBase: models.LibrarySectionBase{Title: "Series", Type: "show"},
		MediaItems:         []models.MediaItem{{RatingKey: "1", TMDB_ID: "126308", Type: "show", Title: "Shōgun", Year: 2024, LibraryTitle: "Series"}},
	})

	for query, want := range map[string]int{"shogun": 1, "Shōgun": 1, "Shōgun Y:2024: ID:126308: L:Series:": 1, "shogun Y:1980:": 0, "shgun": 0} {
		w := httptest.NewRecorder()
		HandleSearch(w, httptest.NewRequest("GET", "/api/search?search_media_items=true&query="+url.QueryEscape(query), nil))
		var response struct {
			Data HandleSearch_Response `json:"data"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
			t.Fatal(err)
		}
		if len(response.Data.MediaItems) != want {
			t.Errorf("%q found %d items, want %d", query, len(response.Data.MediaItems), want)
		}
	}
}
