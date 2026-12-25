package ej

import (
	"aura/config"
	"aura/mediaserver/artwork"
	"aura/mediux"
	"aura/models"
	"encoding/base64"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"testing"
)

const (
	serverFolder = "/config/metadata/library/ab/abc/"
	mediaFolder  = "/media/Movie (2025)/"
	newPicture   = "image /assets/original/backdrop.png"
)

type backdropFile struct{ path, picture string }

// newBackdropServer keeps backdrops like Jellyfin, where moving one swaps the files. With insert, the others move back one place.
func newBackdropServer(t *testing.T, insert bool, deleteStatus int, files ...backdropFile) (*[]backdropFile, *EJ) {
	t.Helper()
	backdrops := &files
	mediuxServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write([]byte("image " + r.URL.Path))
	}))
	t.Cleanup(mediuxServer.Close)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /Items/{key}/Images", func(w http.ResponseWriter, r *http.Request) {
		images := []EmbyJellyItemImagesResponse{}
		for i, file := range *backdrops {
			images = append(images, EmbyJellyItemImagesResponse{ImageType: "Backdrop", ImageIndex: i, ImagePath: file.path})
		}
		writeJSON(w, images)
	})
	mux.HandleFunc("GET /Items/{key}/Images/Backdrop/{index}", func(w http.ResponseWriter, r *http.Request) {
		index, _ := strconv.Atoi(r.PathValue("index"))
		_, _ = w.Write([]byte((*backdrops)[index].picture))
	})
	mux.HandleFunc("POST /Items/{key}/Images/Backdrop", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		picture, _ := base64.StdEncoding.DecodeString(string(body))
		*backdrops = append(*backdrops, backdropFile{serverFolder + "uploaded.png", string(picture)})
	})
	mux.HandleFunc("POST /Items/{key}/Images/Backdrop/{index}/Index", func(w http.ResponseWriter, r *http.Request) {
		index, _ := strconv.Atoi(r.PathValue("index"))
		all := *backdrops
		if insert {
			moved := all[index]
			*backdrops = slices.Insert(slices.Delete(all, index, index+1), 0, moved)
			return
		}
		all[0].picture, all[index].picture = all[index].picture, all[0].picture
	})
	mux.HandleFunc("DELETE /Items/{key}/Images/Backdrop/{index}", func(w http.ResponseWriter, r *http.Request) {
		if deleteStatus != http.StatusNoContent {
			http.Error(w, "no", deleteStatus)
			return
		}
		index, _ := strconv.Atoi(r.PathValue("index"))
		*backdrops = slices.Delete(*backdrops, index, index+1)
		w.WriteHeader(http.StatusNoContent)
	})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	previousConfig, previousMediux := config.Current, mediux.ImagesURL
	t.Cleanup(func() { config.Current, mediux.ImagesURL = previousConfig, previousMediux })
	config.Current.MainMediaServer = "main"
	config.Current.Images.CacheImages.Enabled = false
	mediux.ImagesURL = mediuxServer.URL
	return backdrops, &EJ{Config: config.Config_MediaServer{ID: "other", Type: "Jellyfin", URL: server.URL, ApiToken: "token"}}
}

func TestNewBackdropReplacesTheShownOne(t *testing.T) {
	inServer := func(name, picture string) backdropFile { return backdropFile{serverFolder + name, picture} }
	inMedia := func(name, picture string) backdropFile { return backdropFile{mediaFolder + name, picture} }
	for name, test := range map[string]struct {
		insert bool
		status int
		before []backdropFile
		want   []backdropFile
	}{
		"no backdrop":                      {want: []backdropFile{inServer("uploaded.png", newPicture)}},
		"the server's own":                 {before: []backdropFile{inServer("a.jpg", "old")}, want: []backdropFile{inServer("a.jpg", newPicture)}},
		"only the shown one of three":      {before: []backdropFile{inServer("a.jpg", "old"), inServer("b.jpg", "two"), inServer("c.jpg", "three")}, want: []backdropFile{inServer("a.jpg", newPicture), inServer("b.jpg", "two"), inServer("c.jpg", "three")}},
		"the same picture again":           {before: []backdropFile{inServer("a.jpg", newPicture)}, want: []backdropFile{inServer("a.jpg", newPicture)}},
		"next to the media":                {before: []backdropFile{inMedia("backdrop.jpg", "old")}, want: []backdropFile{inMedia("backdrop.jpg", newPicture)}},
		"others move back":                 {insert: true, before: []backdropFile{inServer("a.jpg", "old"), inServer("b.jpg", "two")}, want: []backdropFile{inServer("uploaded.png", newPicture), inServer("b.jpg", "two")}},
		"others move back, media file":     {insert: true, before: []backdropFile{inMedia("backdrop.jpg", "old")}, want: []backdropFile{inServer("uploaded.png", newPicture), inMedia("backdrop.jpg", "old")}},
		"a failed delete is not a failure": {status: http.StatusForbidden, before: []backdropFile{inServer("a.jpg", "old")}, want: []backdropFile{inServer("a.jpg", newPicture), inServer("uploaded.png", "old")}},
	} {
		t.Run(name, func(t *testing.T) {
			status := test.status
			if status == 0 {
				status = http.StatusNoContent
			}
			backdrops, e := newBackdropServer(t, test.insert, status, slices.Clone(test.before)...)
			movie := &models.MediaItem{Type: "movie", Title: "Movie", RatingKey: "100"}
			if Err := e.DownloadApplyImageToMediaItem(testContext(), movie, artwork.New(models.ImageFile{ID: "backdrop", Type: "backdrop", Extension: "png"})); Err.Message != "" {
				t.Fatal(Err.Message)
			}
			if !slices.Equal(*backdrops, test.want) {
				t.Errorf("backdrops = %v, want %v", *backdrops, test.want)
			}
		})
	}
}

func TestNewCollectionBackdropReplacesTheShownOne(t *testing.T) {
	const folder = "/config/data/collections/300 Collection [boxset]/"
	backdrops, e := newBackdropServer(t, false, http.StatusNoContent, backdropFile{folder + "backdrop.jpg", "old"}, backdropFile{folder + "backdrop1.jpg", "two"})
	collection := &models.CollectionItem{Title: "300 Collection", RatingKey: "300"}
	if Err := e.ApplyCollectionImage(testContext(), collection, artwork.New(models.ImageFile{ID: "backdrop", Type: "collection_backdrop", Extension: "png"})); Err.Message != "" {
		t.Fatal(Err.Message)
	}
	want := []backdropFile{{folder + "backdrop.jpg", newPicture}, {folder + "backdrop1.jpg", "two"}}
	if !slices.Equal(*backdrops, want) {
		t.Errorf("backdrops = %v, want %v", *backdrops, want)
	}
}
