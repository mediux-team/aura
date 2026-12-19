package mediaserver

import (
	"aura/config"
	"aura/logging"
	"aura/mediaserver/artwork"
	"aura/mediux"
	"aura/models"
	"bytes"
	"context"
	"encoding/base64"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
)

// Exercise the real request builders. Plex takes a raw POST, Silo and Tofa
// take different multipart fields, and the other two servers take base64.
func TestArtworkUploads(t *testing.T) {
	previous := config.Current
	t.Cleanup(func() { config.Current = previous })
	config.Current.Mediux.DownloadQuality = "original"
	original, err := os.ReadFile("artwork/testdata/alpha.avif")
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"Plex", "Emby", "Jellyfin", "Silo", "Tofa"} {
		t.Run(kind, func(t *testing.T) {
			var uploads atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == "GET" {
					w.Write([]byte(`{"items":[]}`))
					return
				}
				uploads.Add(1)
				var reader io.Reader = r.Body
				mime := r.Header.Get("Content-Type")
				switch kind {
				case "Plex":
					if r.URL.Query().Has("url") || !strings.HasSuffix(r.URL.Path, "/posters") {
						t.Errorf("expected direct poster upload, got %v", r.URL)
					}
				case "Emby", "Jellyfin":
					reader = base64.NewDecoder(base64.StdEncoding, r.Body)
				case "Silo", "Tofa":
					field := "file"
					if kind == "Silo" {
						field = "image"
						if r.Method == "POST" && (!strings.HasSuffix(r.URL.Path, "/images/upload") || r.FormValue("type") != "poster") {
							t.Errorf("bad Silo upload: %v", r.URL)
						}
					}
					f, h, e := r.FormFile(field)
					if e != nil {
						t.Error(e)
						return
					}
					defer f.Close()
					reader = f
					mime = h.Header.Get("Content-Type")
					if !strings.HasSuffix(h.Filename, ".png") {
						t.Errorf("filename=%s", h.Filename)
					}
				}
				data, e := io.ReadAll(reader)
				if e != nil {
					t.Error(e)
					return
				}
				if kind == "Jellyfin" {
					if mime != "image/avif" || !bytes.Equal(data, original) {
						t.Error("Jellyfin should receive the AVIF")
					}
				} else if _, e := png.Decode(bytes.NewReader(data)); e != nil || mime != "image/png" {
					t.Errorf("expected PNG, got %s: %v", mime, e)
				}
				w.Header().Set("Content-Type", "application/json")
				w.Write([]byte("{}"))
			}))
			defer server.Close()
			client, failure := NewMediaServerClient(&config.Config_MediaServer{Type: kind, URL: server.URL, ApiToken: "test"})
			if failure.Message != "" {
				t.Fatal(failure)
			}
			for _, slot := range []string{"poster", "collection_poster"} {
				source := artwork.New(models.ImageFile{ID: "asset", Type: slot, Extension: "avif"})
				source.Fetch = func(context.Context, models.ImageFile, mediux.ImageQuality, string) (mediux.DownloadedImage, logging.LogErrorInfo) {
					return mediux.DownloadedImage{Data: original, ContentType: "image/avif", Quality: mediux.ImageQualityOriginal}, logging.LogErrorInfo{}
				}
				if slot == "poster" {
					failure = client.DownloadApplyImageToMediaItem(t.Context(), &models.MediaItem{Type: "movie", RatingKey: "100"}, source)
				} else {
					failure = client.ApplyCollectionImage(t.Context(), &models.CollectionItem{RatingKey: "101"}, source)
				}
				if failure.Message != "" {
					t.Fatal(failure)
				}
			}
			if uploads.Load() != 2 {
				t.Errorf("got %d uploads", uploads.Load())
			}
		})
	}
}

func TestLocalArtworkUsesOnlyMatchingServers(t *testing.T) {
	setupSavedOnlyTest(t, false, true)
	// GIF works on Plex but needs PNG on the Silo server with movie 1.
	getImageForSave = func(context.Context, models.ImageFile, mediux.ImageQuality, string) (mediux.DownloadedImage, logging.LogErrorInfo) {
		return mediux.DownloadedImage{Data: []byte("broken GIF"), ContentType: "image/gif", Quality: mediux.ImageQualityOriginal}, logging.LogErrorInfo{}
	}
	saved := false
	saveImageLocally = func(context.Context, *models.MediaItem, models.ImageFile, []byte, string, func(context.Context, *models.MediaItem) (bool, logging.LogErrorInfo)) logging.LogErrorInfo {
		saved = true
		return logging.LogErrorInfo{}
	}
	item := models.MediaItem{Type: "movie", LibraryTitle: "Movies", TMDB_ID: "1"}
	images := []models.ImageFile{{Type: "poster", ID: "p", Extension: "gif"}}
	results, _ := ApplyImages(t.Context(), t.Context(), item, images, nil)
	if !strings.Contains(results[0].Err.Message, "convert image/gif to PNG") || saved || results[0].SavedOnly {
		t.Fatalf("want a retryable error before the local write, got %+v, saved %v", results[0], saved)
	}
	item.TMDB_ID = "unmatched"
	results, _ = ApplyImages(t.Context(), t.Context(), item, images, nil)
	if !results[0].SavedOnly || !saved {
		t.Fatalf("unrelated server forced conversion: %+v", results[0])
	}
}
