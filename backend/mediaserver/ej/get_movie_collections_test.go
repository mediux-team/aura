package ej

import (
	"aura/cache"
	"aura/config"
	"aura/models"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestEJMovieCollectionsHaveTheirAddedDate(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /Users/user/Items", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"Items":[{"Id":"box1","Name":"Alien Collection","Type":"BoxSet"}]}`))
	})
	mux.HandleFunc("GET /Users/user/Items/box1", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"Id":"box1","Name":"Alien Collection","Type":"BoxSet","ChildCount":4,"DateCreated":"2023-11-14T22:13:20.0000000Z","ProviderIds":{"Tmdb":"8091"}}`))
	})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	t.Cleanup(cache.CollectionsStore.ClearAllCollections)
	e := &EJ{Config: config.Config_MediaServer{Type: "Jellyfin", URL: server.URL, ApiToken: "token", UserID: "user"}}

	collections, Err := e.GetMovieCollections(testContext(), models.LibrarySection{LibrarySectionBase: models.LibrarySectionBase{ID: "lib", Title: "Collections"}})
	if Err.Message != "" || len(collections) != 1 || collections[0].AddedAt != 1700000000 {
		t.Errorf("collections = %+v, %s", collections, Err.Message)
	}
}
