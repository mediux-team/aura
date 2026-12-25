package ej

import (
	"aura/config"
	"aura/models"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
)

func TestListLibraryImages(t *testing.T) {
	types := ""
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		types = r.URL.Query().Get("IncludeItemTypes")
		if r.URL.Path != "/Items" || r.URL.Query().Get("ParentId") != "lib" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		// Two pages
		page := `{"Id":"show","Type":"Series","ImageTags":{"Primary":"p","Logo":"l"},"BackdropImageTags":["b1","b2"]},
			{"Id":"s1","Type":"Season","SeriesId":"show","IndexNumber":1,"ImageTags":{"Primary":"s"}}`
		if r.URL.Query().Get("StartIndex") == "2" {
			page = `{"Id":"e2","Type":"Episode","SeriesId":"show","ParentIndexNumber":1,"IndexNumber":2,"ImageTags":{"Primary":"e"}},
				{"Id":"e?","Type":"Episode","SeriesId":"show","ParentIndexNumber":1}`
		}
		_, _ = fmt.Fprintf(w, `{"TotalRecordCount":4,"Items":[%s]}`, page)
	}))
	defer server.Close()
	e := &EJ{Config: config.Config_MediaServer{Type: "Jellyfin", URL: server.URL}}
	section := models.LibrarySection{LibrarySectionBase: models.LibrarySectionBase{ID: "lib", Type: "show"}}

	listed := []string{}
	Err := e.ListLibraryImages(testContext(), section, true, true, func(l models.ListedImages) {
		listed = append(listed, fmt.Sprintf("%s %d %d %s %s/%s/%s", l.TitleKey, l.SeasonNumber, l.EpisodeNumber, l.RatingKey, l.IDs["poster"], l.IDs["backdrop"], l.IDs["logo"]))
	})
	if Err.Message != "" {
		t.Fatal(Err.Message)
	}
	want := []string{"show -1 -1 show p/b1/l", "show 1 -1 s1 s//", "show 1 2 e2 e//"}
	if !slices.Equal(listed, want) || types != "Series,Season,Episode" {
		t.Errorf("listed = %q of %s, want %q", listed, types, want)
	}
}
