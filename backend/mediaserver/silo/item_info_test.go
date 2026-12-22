package silo

import (
	"aura/config"
	"aura/models"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestLibraryLooksUpMoviesTogether(t *testing.T) {
	// 250 movies and a show. Silo's lookup doesn't return movie 7.
	catalog := []map[string]any{{"content_id": "show-1", "type": "series", "title": "Severance"}}
	for i := 1; i <= 250; i++ {
		catalog = append(catalog, map[string]any{"content_id": fmt.Sprintf("movie-%d", i), "type": "movie", "title": fmt.Sprintf("Movie %d", i)})
	}
	lookups, details, supported := []int{}, []string{}, true
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v2/catalog", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"items": catalog, "total": len(catalog)})
	})
	mux.HandleFunc("POST /api/v2/admin/catalog/items/lookup", func(w http.ResponseWriter, r *http.Request) {
		if !supported {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		var body struct {
			Items []struct {
				ContentID string `json:"content_id"`
			} `json:"items"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		lookups = append(lookups, len(body.Items))
		found := []map[string]any{}
		for _, item := range body.Items {
			if item.ContentID != "movie-7" {
				found = append(found, map[string]any{"content_id": item.ContentID, "tmdb_id": item.ContentID[len("movie-"):], "imdb_id": "tt1"})
			}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"items": found, "unmatched": []any{}})
	})
	mux.HandleFunc("GET /api/v2/catalog/items/{id}", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		details = append(details, id)
		_ = json.NewEncoder(w).Encode(map[string]any{"content_id": id, "tmdb_id": "7", "season_count": 2, "episode_count": 19})
	})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	itemInfoMu.Lock()
	previousInfo, previousLoaded := itemInfoStore, itemInfoLoaded
	itemInfoMu.Unlock()
	setInfo := func(info map[string]siloItemInfo) {
		itemInfoMu.Lock()
		defer itemInfoMu.Unlock()
		itemInfoStore, itemInfoLoaded = info, true
	}
	t.Cleanup(func() {
		setInfo(previousInfo)
		itemInfoLoaded = previousLoaded
	})

	s := &Silo{Config: config.Config_MediaServer{ID: "other", Type: "Silo", URL: server.URL, UserID: "profile"}}
	section := models.LibrarySection{LibrarySectionBase: models.LibrarySectionBase{ID: "1", Type: "mixed", Title: "Library"}}
	load := func(name string, wantLookups []int, wantDetails int) {
		t.Helper()
		lookups, details = []int{}, []string{}
		items, _, _, Err := s.GetLibrarySectionItems(testContext(), section, "0", "500")
		if Err.Message != "" || len(items) != 251 {
			t.Fatalf("%s: %d items, %s", name, len(items), Err.Message)
		}
		if items[0].EpisodeCount != 19 || items[250].TMDB_ID == "" {
			t.Errorf("%s: show %+v, last movie %+v", name, items[0], items[250])
		}
		if fmt.Sprint(lookups) != fmt.Sprint(wantLookups) || len(details) != wantDetails {
			t.Errorf("%s: lookups %v, %d details, want %v and %d", name, lookups, len(details), wantLookups, wantDetails)
		}
	}

	// The show and the movie the lookup didn't return get their details
	setInfo(map[string]siloItemInfo{"movie-1": {TMDB_ID: "1", UpdatedAt: time.Now()}, "movie-2": {TMDB_ID: "2", UpdatedAt: time.Now().Add(-itemInfoMaxAge)}})
	load("first load", []int{200, 49}, 2)
	// Nothing is asked for again
	load("second load", nil, 0)
	// Without the lookup, every item gets its details
	supported = false
	setInfo(map[string]siloItemInfo{})
	load("older Silo", nil, 251)
}
