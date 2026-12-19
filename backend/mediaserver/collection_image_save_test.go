package mediaserver

import (
	"aura/config"
	"aura/logging"
	"aura/mediaserver/artwork"
	"aura/mediux"
	"aura/models"
	"context"
	"slices"
	"sync"
	"testing"
)

// collectionFake records the collection images applied
type collectionFake struct {
	fakeMediaServer
}

func (f collectionFake) ApplyCollectionImage(ctx context.Context, collection *models.CollectionItem, source *artwork.Image) logging.LogErrorInfo {
	f.record("applied " + source.File.Type)
	return logging.LogErrorInfo{}
}

func TestSaveApplyCollectionImage(t *testing.T) {
	previousConfig, previousGet, previousSave := config.Current, getImageForSave, saveCollectionImageLocally
	t.Cleanup(func() {
		config.Current, getImageForSave, saveCollectionImageLocally = previousConfig, previousGet, previousSave
	})

	config.Current.MediaServer.Type = "Plex"
	calls := []string{}
	fake := collectionFake{fakeMediaServer{calls: &calls, details: new(int), mu: &sync.Mutex{}}}
	getImageForSave = func(ctx context.Context, image models.ImageFile, quality mediux.ImageQuality, label string) (mediux.DownloadedImage, logging.LogErrorInfo) {
		return mediux.DownloadedImage{Data: []byte("image"), ContentType: "image/jpeg", Quality: mediux.ImageQualityOriginal}, logging.LogErrorInfo{}
	}
	saveCollectionImageLocally = func(ctx context.Context, collection models.CollectionItem, image models.ImageFile, data []byte, imageType string) logging.LogErrorInfo {
		calls = append(calls, "saved "+image.Type)
		return logging.LogErrorInfo{}
	}
	collection := &models.CollectionItem{Title: "300 Collection", LibraryTitle: "Movies", RatingKey: "1"}
	poster := models.ImageFile{ID: "p", Type: "collection_poster"}

	for _, tc := range []struct {
		name        string
		saveLocally bool
		path        string
		applyImages bool
		want        []string
		savedOnly   bool
	}{
		{"no path, only applied", true, "", true, []string{": applied collection_poster"}, false},
		{"no path with Apply Images off, still applied", true, "", false, []string{": applied collection_poster"}, false},
		{"saving off, only applied", false, "/images", true, []string{": applied collection_poster"}, false},
		{"path, saved then applied", true, "/images", true, []string{"saved collection_poster", ": applied collection_poster"}, false},
		{"path with Apply Images off, saved only", true, "/images", false, []string{"saved collection_poster"}, true},
	} {
		calls = calls[:0]
		config.Current.Images.SaveImagesLocally.Enabled = tc.saveLocally
		config.Current.Images.SaveImagesLocally.Path = tc.path
		config.Current.UserPreferences.ApplyImages = tc.applyImages
		savedOnly, Err := saveApplyCollectionImage(context.Background(), fake, collection, poster)
		if Err.Message != "" || savedOnly != tc.savedOnly || !slices.Equal(calls, tc.want) {
			t.Errorf("%s: saved only = %v, calls = %v, err = %q", tc.name, savedOnly, calls, Err.Message)
		}
	}
}
