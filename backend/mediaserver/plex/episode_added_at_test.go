package plex

import (
	"aura/config"
	"aura/models"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
)

func TestLatestEpisodeAddedAtIsLoadedOnceInPages(t *testing.T) {
	// 2,500 episodes of two shows, the newest is on the last page
	episodes := []map[string]any{}
	for i := range 2500 {
		episodes = append(episodes, map[string]any{"grandparentRatingKey": strconv.Itoa(10 + i%2), "addedAt": 1000 + i})
	}
	episodeRequests, failing := 0, false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		start, _ := strconv.Atoi(query.Get("X-Plex-Container-Start"))
		size, _ := strconv.Atoi(query.Get("X-Plex-Container-Size"))
		entries := []map[string]any{
			{"ratingKey": "10", "type": "show", "title": "Severance", "guid": "plex://show/1", "Guid": []map[string]string{{"id": "tmdb://95396"}}},
			{"ratingKey": "11", "type": "show", "title": "Dark", "guid": "plex://show/2", "Guid": []map[string]string{{"id": "tmdb://70523"}}},
		}
		if query.Get("type") == "4" {
			episodeRequests++
			if failing {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			if size > episodePageSize {
				t.Errorf("asked for %d episodes at once", size)
			}
			entries = episodes
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"MediaContainer": map[string]any{
			"title1": "Series", "totalSize": len(entries), "Metadata": entries[min(start, len(entries)):min(start+size, len(entries))],
		}})
	}))
	t.Cleanup(server.Close)
	previous := config.Current
	t.Cleanup(func() { config.Current = previous })
	config.Current.MainMediaServer = "main"

	p := &Plex{Config: config.Config_MediaServer{ID: "other", Type: "Plex", URL: server.URL, ApiToken: "token", EnableSortByEpisodeAddedDate: true}}
	section := models.LibrarySection{LibrarySectionBase: models.LibrarySectionBase{ID: "2", Type: "show", Title: "Series"}}
	load := func(start string, want int64) {
		t.Helper()
		items, _, _, Err := p.GetLibrarySectionItems(testContext(), section, start, "1")
		if Err.Message != "" || len(items) != 1 {
			t.Fatalf("items = %v, %s", items, Err.Message)
		}
		if items[0].LatestEpisodeAddedAt != want {
			t.Errorf("latest episode of %s = %d, want %d", items[0].Title, items[0].LatestEpisodeAddedAt, want)
		}
	}

	load("0", 3498)
	load("1", 3499)
	if episodeRequests != 3 {
		t.Errorf("episode requests = %d, want 3 for both pages of shows", episodeRequests)
	}

	// Loading the library again gets the new dates
	episodes[0]["addedAt"] = 9000
	load("0", 9000)

	// The shows still load without the dates
	failing = true
	load("0", 0)
}
