package silo

import (
	"aura/cache"
	"aura/config"
	"aura/models"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSiloMovieCollectionsHaveTheirAddedDate(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"items":[{"id":"c1","title":"Alien Collection","item_count":4,"library_id":"2","created_at":"2023-11-14T22:13:20.000Z"},{"id":"c2","title":"No Date","item_count":1}]}`))
	}))
	t.Cleanup(server.Close)
	t.Cleanup(cache.CollectionsStore.ClearAllCollections)
	s := &Silo{Config: config.Config_MediaServer{Type: "Silo", URL: server.URL, ApiToken: "token"}}

	collections, Err := s.GetMovieCollections(testContext(), models.LibrarySection{LibrarySectionBase: models.LibrarySectionBase{ID: "2", Title: "Movies", Type: "movie"}})
	if Err.Message != "" || len(collections) != 2 || collections[0].AddedAt != 1700000000 || collections[1].AddedAt != 0 {
		t.Errorf("collections = %+v, %s", collections, Err.Message)
	}
}
