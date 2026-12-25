package mediaserver

import (
	"aura/config"
	"aura/logging"
	"aura/mediux"
	"aura/models"
	"context"
	"slices"
	"testing"
)

// setupSavedOnlyTest fakes the main media server, MediUX and the local save, and returns what each was asked to do
func setupSavedOnlyTest(t *testing.T, applyImages, saveLocally bool) (calls *[]string) {
	t.Helper()
	calls, _ = setupOtherMediaServersTest(t)
	previousMain, previousGet, previousSave := newMainMediaServerClient, getImageForSave, saveImageLocally
	t.Cleanup(func() {
		newMainMediaServerClient, getImageForSave, saveImageLocally = previousMain, previousGet, previousSave
	})
	config.Current.UserPreferences.ApplyImages = applyImages
	config.Current.Images.SaveImagesLocally.Enabled = saveLocally

	newMainMediaServerClient = newOtherMediaServerClient
	getImageForSave = func(ctx context.Context, image models.ImageFile, quality mediux.ImageQuality, label string) (mediux.DownloadedImage, logging.LogErrorInfo) {
		return mediux.DownloadedImage{Data: []byte("image"), ContentType: "jpg", Quality: mediux.ImageQualityOriginal}, logging.LogErrorInfo{}
	}
	saveImageLocally = func(ctx context.Context, item *models.MediaItem, image models.ImageFile, data []byte, imageType string,
		getMediaItemDetails func(ctx context.Context, item *models.MediaItem) (bool, logging.LogErrorInfo)) logging.LogErrorInfo {
		*calls = append(*calls, "saved "+item.RatingKey)
		return logging.LogErrorInfo{}
	}
	return calls
}

func applyPoster(t *testing.T) ImageResult {
	t.Helper()
	item := models.MediaItem{TMDB_ID: "1", Type: "movie", LibraryTitle: "Movies", RatingKey: "100"}
	results, _ := ApplyImages(context.Background(), context.Background(), item, []models.ImageFile{{ID: "p", Type: "poster"}}, nil)
	if len(results) != 1 || results[0].Err.Message != "" {
		t.Fatalf("results = %+v", results)
	}
	return results[0]
}

func TestApplyImagesOffSavesOnly(t *testing.T) {
	calls := setupSavedOnlyTest(t, false, true)

	result := applyPoster(t)
	// Saved next to the media, not applied on the main or other media servers
	if want := []string{"saved 100"}; !slices.Equal(*calls, want) {
		t.Errorf("calls = %v, want %v", *calls, want)
	}
	if !result.SavedOnly {
		t.Error("result isn't marked saved only")
	}
}

func TestApplyImagesOffWithoutSavingStillApplies(t *testing.T) {
	calls := setupSavedOnlyTest(t, false, false)

	result := applyPoster(t)
	slices.Sort(*calls)
	// Images go somewhere: without saving locally they are applied
	if want := []string{"main: image 100", "plex2: image 998", "silo: image movie-tmdb-1"}; !slices.Equal(*calls, want) {
		t.Errorf("calls = %v, want %v", *calls, want)
	}
	if result.SavedOnly {
		t.Error("an applied image is marked saved only")
	}
}
