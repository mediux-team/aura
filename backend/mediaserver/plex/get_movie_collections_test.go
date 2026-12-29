package plex

import (
	"aura/cache"
	"aura/config"
	"aura/models"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPlexMovieCollectionsHaveTheirAddedDate(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"MediaContainer":{"Metadata":[{"ratingKey":"900","index":7,"title":"Alien Collection","type":"collection","childCount":4,"addedAt":1700000000,"updatedAt":1800000000}]}}`))
	}))
	t.Cleanup(server.Close)
	t.Cleanup(cache.CollectionsStore.ClearAllCollections)
	p := &Plex{Config: config.Config_MediaServer{Type: "Plex", URL: server.URL, ApiToken: "token"}}

	collections, Err := p.GetMovieCollections(testContext(), models.LibrarySection{LibrarySectionBase: models.LibrarySectionBase{ID: "2", Title: "Movies", Type: "movie"}})
	if Err.Message != "" || len(collections) != 1 || collections[0].AddedAt != 1700000000 {
		t.Errorf("collections = %+v, %s", collections, Err.Message)
	}
}
