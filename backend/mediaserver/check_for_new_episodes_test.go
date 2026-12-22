package mediaserver

import (
	"aura/cache"
	"aura/config"
	"aura/models"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestCheckForNewEpisodes(t *testing.T) {
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	episodes, failing := "", false
	asked := []string{}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v2/libraries", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"items":[{"id":"1","name":"Movies","type":"movies","enabled":true},{"id":"2","name":"Series","type":"series","enabled":true}]}`))
	})
	mux.HandleFunc("GET /api/v2/admin/catalog/items", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("library_id") != "2" || r.URL.Query().Get("type") != "episode" {
			t.Errorf("asked for %s", r.URL.RawQuery)
		}
		asked = append(asked, r.URL.Query().Get("added_after"))
		if failing {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		_, _ = w.Write([]byte(`{"items":[` + episodes + `],"page":{"has_more":false}}`))
	})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	previous := config.Current
	reset := func() {
		cache.LibraryStore.ClearAllSections()
		clear(newEpisodes.lastCheck)
		clear(newEpisodes.found)
	}
	t.Cleanup(func() {
		config.Current = previous
		reset()
	})
	reset()
	series := models.LibrarySectionBase{ID: "2", Title: "Series", Type: "show"}
	config.Current.MainMediaServer = "silo"
	config.Current.MediaServer = config.Config_MediaServer{ID: "silo", Type: "Silo", URL: server.URL, UserID: "profile", Libraries: []models.LibrarySection{
		{LibrarySectionBase: models.LibrarySectionBase{ID: "1", Title: "Movies", Type: "movie"}},
		{LibrarySectionBase: series},
	}}
	cache.LibraryStore.UpdateSection(&models.LibrarySection{LibrarySectionBase: series, MediaItems: []models.MediaItem{
		{RatingKey: "severance", TMDB_ID: "95396", Type: "show", Title: "Severance", LibraryTitle: "Series"},
	}})

	check := func(name string, at time.Time, wantSince string, want int) {
		t.Helper()
		asked = nil
		shows := CheckForNewEpisodes(context.Background(), at)
		if len(shows) != want || (want == 1 && shows[0].TMDB_ID != "95396") {
			t.Errorf("%s: shows = %+v, want %d", name, shows, want)
		}
		if len(asked) != 1 || asked[0] != wantSince {
			t.Errorf("%s: asked for episodes since %v, want %s", name, asked, wantSince)
		}
	}

	// The first check looks at the last day. A show aura doesn't have is left out.
	episodes = `{"series_id":"severance","added_at":"2026-12-22T11:55:00Z"},{"series_id":"severance","added_at":"2026-12-22T11:56:00Z"},{"series_id":"unknown","added_at":"2026-12-22T11:56:00Z"}`
	check("first check", now, "2026-12-21T12:00:00Z", 1)
	// The next check also looks at the hour before the last one, without finding the same episodes again
	check("same episodes", now.Add(10*time.Minute), "2026-12-22T11:00:00Z", 0)
	// After a failed check, the next one looks from the same time again
	failing = true
	check("failed check", now.Add(20*time.Minute), "2026-12-22T11:10:00Z", 0)
	failing = false
	episodes += `,{"series_id":"severance","added_at":"2026-12-22T12:25:00Z"}`
	check("another episode", now.Add(30*time.Minute), "2026-12-22T11:10:00Z", 1)

	// The other media servers can't list them
	asked = nil
	config.Current.MediaServer.Type = "Plex"
	if shows := CheckForNewEpisodes(context.Background(), now); len(shows) != 0 || len(asked) != 0 {
		t.Errorf("Plex: shows = %+v, asked %v", shows, asked)
	}
}
