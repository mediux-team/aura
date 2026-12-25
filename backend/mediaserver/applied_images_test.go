package mediaserver

import (
	"aura/cache"
	"aura/config"
	"aura/database"
	"aura/logging"
	"aura/mediaserver/artwork"
	"aura/mediux"
	"aura/models"
	"context"
	"slices"
	"sync"
	"testing"
)

// fakeImageIDServer gives an ID for each image, except the types in noID, and can't apply the types in fails
type fakeImageIDServer struct {
	fakeMediaServer
	fails, noID []string
	reads       *int
}

func (f fakeImageIDServer) DownloadApplyImageToMediaItem(ctx context.Context, item *models.MediaItem, source *artwork.Image) logging.LogErrorInfo {
	if slices.Contains(f.fails, source.File.Type) {
		return logging.LogErrorInfo{Message: "Failed to apply the image"}
	}
	return logging.LogErrorInfo{}
}

func (f fakeImageIDServer) GetImageIDs(ctx context.Context, item models.MediaItem, images []models.ImageFile) (map[string]models.ServerImage, logging.LogErrorInfo) {
	f.mu.Lock()
	*f.reads++
	f.mu.Unlock()
	ids := map[string]models.ServerImage{}
	for _, image := range images {
		if !slices.Contains(f.noID, image.Type) {
			ids[models.ImageSpot(image)] = models.ServerImage{ID: item.RatingKey + " " + image.ID, PictureHash: "hash"}
		}
	}
	return ids, logging.LogErrorInfo{}
}

// noHashServer gives IDs without a hash, like Jellyfin
type noHashServer struct{}

func (noHashServer) GetImageIDs(ctx context.Context, item models.MediaItem, images []models.ImageFile) (map[string]models.ServerImage, logging.LogErrorInfo) {
	ids := map[string]models.ServerImage{}
	for _, image := range images {
		ids[models.ImageSpot(image)] = models.ServerImage{ID: "tag"}
	}
	return ids, logging.LogErrorInfo{}
}

func TestAppliedImagesKeepTheUploadedHash(t *testing.T) {
	previousSave := saveAppliedImages
	t.Cleanup(func() { saveAppliedImages = previousSave })
	hashes := map[string]string{}
	saveAppliedImages = func(ctx context.Context, images []database.AppliedImage) logging.LogErrorInfo {
		for _, image := range images {
			hashes[image.ServerID] = image.PictureHash
		}
		return logging.LogErrorInfo{}
	}

	source := artwork.New(models.ImageFile{ID: "p", Type: "poster"})
	source.Fetch = func(context.Context, models.ImageFile, mediux.ImageQuality, string) (mediux.DownloadedImage, logging.LogErrorInfo) {
		return mediux.DownloadedImage{Data: []byte("abc"), ContentType: "image/jpeg"}, logging.LogErrorInfo{}
	}
	if _, _, Err := source.Bytes(context.Background(), "Jellyfin"); Err.Message != "" {
		t.Fatal(Err.Message)
	}
	ctx, applied := withAppliedImages(context.Background())
	movie := models.MediaItem{TMDB_ID: "1", Type: "movie", LibraryTitle: "Movies", RatingKey: "100"}
	for _, server := range []string{"Jellyfin", "Silo"} {
		addAppliedImage(ctx, config.Config_MediaServer{ID: server, Type: server}, movie, movie, source)
	}
	for _, s := range applied.servers {
		s.save(ctx, noHashServer{})
	}
	// Silo converts the file, so the hash of what was uploaded says nothing about it
	if want := "a9993e364706816aba3e25717850c26c9cd0d89d"; hashes["Jellyfin"] != want || hashes["Silo"] != "" {
		t.Errorf("hashes = %q, want %s for Jellyfin only", hashes, want)
	}
}

func TestApplyImagesSavesTheImageIDs(t *testing.T) {
	calls, details := setupOtherMediaServersTest(t)
	previousMain, previousSave, previousDelete := newMainMediaServerClient, saveAppliedImages, deleteAppliedImages
	t.Cleanup(func() {
		newMainMediaServerClient, saveAppliedImages, deleteAppliedImages = previousMain, previousSave, previousDelete
		cache.LibraryStore.ClearAllSections()
	})
	base := fakeMediaServer{calls: calls, details: details, mu: &sync.Mutex{}}
	reads := 0
	client := func(server *config.Config_MediaServer) (MediaServerInterface, logging.LogErrorInfo) {
		f := fakeImageIDServer{fakeMediaServer: base, reads: &reads}
		f.server = *server
		switch server.ID {
		case "silo":
			f.noID = []string{"logo"}
		case "plex2":
			f.fails = []string{"backdrop"}
		}
		return f, logging.LogErrorInfo{}
	}
	newMainMediaServerClient, newOtherMediaServerClient = client, client

	var mu sync.Mutex
	saved, forgotten := []string{}, []string{}
	describe := func(image database.AppliedImage) string {
		return image.ServerID + " " + image.LibraryTitle + " " + image.ImageType + ": " + image.ServerImageID
	}
	saveAppliedImages = func(ctx context.Context, images []database.AppliedImage) logging.LogErrorInfo {
		mu.Lock()
		defer mu.Unlock()
		for _, image := range images {
			if !image.FromDownload || image.PictureHash != "hash" || image.SavedAt == 0 || image.TMDB_ID != "1" {
				t.Errorf("saved image = %+v, want it from a download", image)
			}
			saved = append(saved, describe(image))
		}
		return logging.LogErrorInfo{}
	}
	deleteAppliedImages = func(ctx context.Context, images []database.AppliedImage) logging.LogErrorInfo {
		mu.Lock()
		defer mu.Unlock()
		for _, image := range images {
			forgotten = append(forgotten, describe(image))
		}
		return logging.LogErrorInfo{}
	}

	// Silo has one item for Movies and 4K Movies, the main Plex server has two
	movie := models.MediaItem{TMDB_ID: "1", Type: "movie", LibraryTitle: "Movies", RatingKey: "100"}
	movie4K := models.MediaItem{TMDB_ID: "1", Type: "movie", LibraryTitle: "4K Movies", RatingKey: "101"}
	cache.LibraryStore.UpdateSection(movieSection("Movies", movie))
	cache.LibraryStore.UpdateSection(movieSection("4K Movies", movie4K))
	cache.ServerLibraryStore("silo").UpdateSection(movieSection("4K",
		models.MediaItem{TMDB_ID: "1", Type: "movie", RatingKey: "movie-tmdb-1", LibraryTitle: "4K"},
	))

	images := []models.ImageFile{{ID: "p", Type: "poster"}, {ID: "b", Type: "backdrop"}, {ID: "l", Type: "logo"}, {ID: "s", Type: "square_art"}}
	results, _ := ApplyImages(context.Background(), context.Background(), movie, images, nil)
	for _, result := range results {
		if result.Err.Message != "" {
			t.Fatalf("result = %+v, want every image applied", result)
		}
	}

	want := []string{
		"main Movies backdrop: 100 b", "main Movies logo: 100 l", "main Movies poster: 100 p", "main Movies square_art: 100 s",
		// The backdrop failed on Plex 2, so its old image isn't saved as the right one
		"plex2 Movies logo: 998 l", "plex2 Movies poster: 998 p", "plex2 Movies square_art: 998 s",
		// Both libraries show Silo's image, and Silo has no square art
		"silo 4K Movies backdrop: movie-tmdb-1 b", "silo 4K Movies poster: movie-tmdb-1 p",
		"silo Movies backdrop: movie-tmdb-1 b", "silo Movies poster: movie-tmdb-1 p",
	}
	slices.Sort(saved)
	if !slices.Equal(saved, want) {
		t.Errorf("saved = %q, want %q", saved, want)
	}
	// The ID saved before is for the logo it replaced
	slices.Sort(forgotten)
	if want := []string{"silo 4K Movies logo: ", "silo Movies logo: "}; !slices.Equal(forgotten, want) {
		t.Errorf("forgotten = %q, want %q", forgotten, want)
	}
	// Once for each media server, not for each image
	if reads != 3 {
		t.Errorf("reads = %d, want 3", reads)
	}

	// The main media server only
	saved = nil
	ApplyImagesToMainMediaServer(context.Background(), context.Background(), movie, images[:1], nil)
	if want := []string{"main Movies poster: 100 p"}; !slices.Equal(saved, want) {
		t.Errorf("saved = %q, want %q", saved, want)
	}
}
