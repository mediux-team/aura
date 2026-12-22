package silo

import (
	"aura/cache"
	"aura/config"
	"aura/models"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestLatestEpisodeAddedAt(t *testing.T) {
	shows := []map[string]any{
		{"content_id": "series-tvdb-1", "type": "series", "title": "Severance", "added_at": "2026-11-09T01:00:00Z"},
		{"content_id": "series-tvdb-2", "type": "series", "title": "Dark", "added_at": "2026-11-09T01:00:00Z"},
	}
	episodeRequests, failing := 0, false
	newest := "2026-12-22T05:15:02.859Z"
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v2/catalog", func(w http.ResponseWriter, r *http.Request) {
		items := shows[:1]
		if r.URL.Query().Get("seek") == "1" {
			items = shows[1:]
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"items": items, "total": 2})
	})
	mux.HandleFunc("GET /api/v2/admin/catalog/items", func(w http.ResponseWriter, r *http.Request) {
		episodeRequests++
		query := r.URL.Query()
		if query.Get("library_id") != "2" || query.Get("type") != "episode" {
			t.Errorf("asked for %s", r.URL.RawQuery)
		}
		switch {
		case failing:
			w.WriteHeader(http.StatusForbidden)
		case query.Get("cursor") == "":
			_, _ = w.Write([]byte(`{"items":[{"series_id":"series-tvdb-1","added_at":"` + newest + `"},{"series_id":"series-tvdb-2","added_at":"2026-11-09T01:07:36Z"}],"page":{"has_more":true,"next_cursor":"next"}}`))
		default:
			_, _ = w.Write([]byte(`{"items":[{"series_id":"series-tvdb-1","added_at":"2026-11-09T01:07:36Z"},{"series_id":"series-tvdb-2","added_at":"2026-12-01T10:00:00Z"}],"page":{"has_more":false}}`))
		}
	})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	previous := config.Current
	config.Current.MainMediaServer = "silo"
	itemInfoMu.Lock()
	previousInfo, previousLoaded := itemInfoStore, itemInfoLoaded
	itemInfoStore = map[string]siloItemInfo{
		"series-tvdb-1": {TMDB_ID: "95396", UpdatedAt: time.Now()},
		"series-tvdb-2": {TMDB_ID: "70523", UpdatedAt: time.Now()},
	}
	itemInfoLoaded = true
	itemInfoMu.Unlock()
	t.Cleanup(func() {
		config.Current = previous
		itemInfoMu.Lock()
		itemInfoStore, itemInfoLoaded = previousInfo, previousLoaded
		itemInfoMu.Unlock()
		cache.LibraryStore.ClearAllSections()
	})

	s := &Silo{Config: config.Config_MediaServer{ID: "silo", Type: "Silo", URL: server.URL, UserID: "profile"}}
	section := models.LibrarySection{LibrarySectionBase: models.LibrarySectionBase{ID: "2", Type: "show", Title: "Series"}}
	unix := func(value string) int64 {
		date, err := time.Parse(time.RFC3339, value)
		if err != nil {
			t.Fatal(err)
		}
		return date.Unix()
	}
	load := func(s *Silo, start string, want int64) {
		t.Helper()
		items, _, _, Err := s.GetLibrarySectionItems(testContext(), section, start, "1")
		if Err.Message != "" || len(items) != 1 {
			t.Fatalf("items = %v, %s", items, Err.Message)
		}
		if items[0].LatestEpisodeAddedAt != want {
			t.Errorf("latest episode of %s = %d, want %d", items[0].Title, items[0].LatestEpisodeAddedAt, want)
		}
	}

	// Every page of shows uses the same episode dates
	load(s, "0", unix(newest))
	load(s, "1", unix("2026-12-01T10:00:00Z"))
	if episodeRequests != 2 {
		t.Errorf("episode requests = %d, want 2", episodeRequests)
	}

	// Loading the library again gets the new dates
	newest = "2026-12-23T05:00:00Z"
	load(s, "0", unix(newest))

	// The newest items and the other media servers don't need them
	episodeRequests = 0
	if items, _, _, Err := s.GetNewestLibrarySectionItems(testContext(), section, "0", "1"); Err.Message != "" || len(items) != 1 {
		t.Errorf("newest items = %v, %s", items, Err.Message)
	}
	other := &Silo{Config: s.Config}
	other.Config.ID = "other"
	load(other, "0", 0)
	if episodeRequests != 0 {
		t.Errorf("episode requests = %d, want none", episodeRequests)
	}

	// The shows still load without the dates
	failing = true
	load(s, "0", 0)
}
