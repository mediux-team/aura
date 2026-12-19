package mediux

import (
	"aura/config"
	"aura/models"
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

func TestImageCache(t *testing.T) {
	folder := t.TempDir()

	if _, _, found := readCachedImage(folder, "asset_20260101000000"); found {
		t.Fatal("an image that was never cached should not be found")
	}

	cacheImage(folder, "asset_20260101000000.png", []byte("png data"), "")
	data, imageType, found := readCachedImage(folder, "asset_20260101000000")
	if !found || imageType != "image/png" || !bytes.Equal(data, []byte("png data")) {
		t.Errorf("cached image = %q, %q, found %v", data, imageType, found)
	}

	// Only the image is left in the folder
	if entries, _ := os.ReadDir(folder); len(entries) != 1 {
		t.Errorf("files in the cache folder = %d, want 1", len(entries))
	}
}

func TestDownloadSourceAndCache(t *testing.T) {
	skipAPIConfig(t)
	prevConfig, prevURL := config.Current, ImagesURL
	prevFull, prevOptimized := FullTempImageFolder, OptimizedTempImageFolder
	t.Cleanup(func() {
		config.Current, ImagesURL = prevConfig, prevURL
		FullTempImageFolder, OptimizedTempImageFolder = prevFull, prevOptimized
	})
	config.Current.Images.CacheImages.Enabled = false
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/assets/jpg/asset.jpg":
			http.NotFound(w, r)
		case "/assets/original/asset.jpg":
			w.Header().Set("Content-Type", "image/jpeg")
			w.Write([]byte("original"))
		default:
			t.Errorf("unexpected request %s", r.URL)
			w.WriteHeader(500)
		}
	}))
	defer host.Close()
	ImagesURL = host.URL
	config.Current.Mediux.DownloadQuality = "optimized"
	image := models.ImageFile{ID: "asset", Type: "poster", Extension: "jpg"}
	check := func(quality ImageQuality, want string) {
		t.Helper()
		result, err := FetchImage(testContext(), image, ImageQualityOriginal, "")
		if err.Message != "" || result.Quality != quality || string(result.Data) != want {
			t.Fatalf("got %+v, %v; want %s %s", result, err, quality, want)
		}
	}
	check(ImageQualityOriginal, "original")

	FullTempImageFolder, OptimizedTempImageFolder = t.TempDir(), t.TempDir()
	config.Current.Images.CacheImages.Enabled = true
	cacheImage(FullTempImageFolder, "asset.jpg", []byte("old optimized"), "")
	cacheImage(FullTempImageFolder, "asset-original.png", []byte("png"), "")
	cacheImage(OptimizedTempImageFolder, "asset.jpg", []byte("optimized"), "")
	image.Extension = "png"
	check(ImageQualityOptimized, "optimized")
	image.Type = "collection_logo"
	check(ImageQualityOriginal, "png")
	image.Type = "poster"
	config.Current.Mediux.DownloadQuality = "original"
	check(ImageQualityOriginal, "png")
}

func TestOptimizedWithoutJPG(t *testing.T) {
	previous := config.Current.Mediux.DownloadQuality
	config.Current.Mediux.DownloadQuality = "optimized"
	loadedConfig.Lock()
	disabled := loadedConfig.jpgDisabled
	loadedConfig.jpgDisabled = true
	loadedConfig.Unlock()
	t.Cleanup(func() {
		config.Current.Mediux.DownloadQuality = previous
		loadedConfig.Lock()
		loadedConfig.jpgDisabled = disabled
		loadedConfig.Unlock()
	})
	if UsesJPG(models.ImageFile{Type: "poster", Extension: "png"}) {
		t.Error("ignored disabled JPG copies")
	}
	loadedConfig.Lock()
	loadedConfig.jpgDisabled = false
	loadedConfig.Unlock()
	if UsesJPG(models.ImageFile{Type: "poster", Extension: "svg"}) {
		t.Error("SVG has no JPG copy")
	}
}
