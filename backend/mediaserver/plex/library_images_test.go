package plex

import (
	"aura/config"
	"aura/logging"
	"aura/models"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
)

func TestListLibraryImages(t *testing.T) {
	pages := map[string][]string{
		"2": {`{"ratingKey":"1","index":1,"updatedAt":10}`},
		"3": {`{"ratingKey":"11","parentRatingKey":"1","index":1,"updatedAt":11}`, `{"ratingKey":"12","parentRatingKey":"1","index":2,"updatedAt":12}`},
		"4": {`{"ratingKey":"121","parentRatingKey":"12","grandparentRatingKey":"1","parentIndex":2,"index":1,"updatedAt":13}`, `{"ratingKey":"122","grandparentRatingKey":"1","parentIndex":2}`},
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		if r.URL.Path != "/library/sections/7/all" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		items := pages[query.Get("type")]
		// Season 2 has an overlay
		if query.Get("label") == "Overlay" {
			items = nil
			if query.Get("type") == "3" {
				items = pages["3"][1:]
			}
		}
		// One item in each page
		start := 0
		_, _ = fmt.Sscan(query.Get("X-Plex-Container-Start"), &start)
		page := ""
		if start < len(items) {
			page = items[start]
		}
		_, _ = fmt.Fprintf(w, `{"MediaContainer":{"totalSize":%d,"Metadata":[%s]}}`, len(items), page)
	}))
	defer server.Close()
	ctx, _ := logging.CreateLoggingContext(context.Background(), "test")
	p := &Plex{Config: config.Config_MediaServer{Type: "Plex", URL: server.URL}}
	section := models.LibrarySection{LibrarySectionBase: models.LibrarySectionBase{ID: "7", Type: "show"}}

	listed := []string{}
	Err := p.ListLibraryImages(ctx, section, true, true, func(l models.ListedImages) {
		listed = append(listed, fmt.Sprintf("%s %d %d %s %d %v", l.TitleKey, l.SeasonNumber, l.EpisodeNumber, l.RatingKey, l.UpdatedAt, l.HasOverlay))
	})
	if Err.Message != "" {
		t.Fatal(Err.Message)
	}
	// An episode without a number is left out
	want := []string{"1 -1 -1 1 10 false", "1 1 -1 11 11 false", "1 2 -1 12 12 true", "1 2 1 121 13 false"}
	if !slices.Equal(listed, want) {
		t.Errorf("listed = %q, want %q", listed, want)
	}

	section.ID = "8"
	if Err := p.ListLibraryImages(ctx, section, true, true, func(models.ListedImages) {}); Err.Message == "" {
		t.Error("a library that can't be read gives no error")
	}
}
