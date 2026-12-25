package artwork

import (
	"aura/config"
	"aura/logging"
	"aura/mediux"
	"aura/models"
	"bytes"
	"context"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"os"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
)

func TestSupportedFormats(t *testing.T) {
	for server, want := range map[string][]string{
		"Plex":     {"jpg", "png", "webp", "gif"},
		"Jellyfin": {"jpg", "png", "webp", "gif", "svg", "avif"},
		"Silo":     {"jpg", "png", "webp"},
		"Tofa":     {"jpg", "png", "webp"},
		"Emby":     {"jpg", "png"},
	} {
		for _, format := range []string{"jpg", "png", "webp", "gif", "svg", "avif"} {
			if SupportsImageFormat(server, format) != slices.Contains(want, format) {
				t.Errorf("%s %s", server, format)
			}
		}
	}
	if !SupportsImageFormat("Jellyfin", "image/svg+xml; charset=utf-8") || !SupportsImageFormat("Emby", "image/jpeg") || !SupportsImageFormat("Plex", ".WEBP") {
		t.Error("MIME or extension aliases not recognized")
	}
	if SupportsImageFormat("unknown", "jpg") || SupportsImageFormat("Plex", "bmp") {
		t.Error("unknown server or format accepted")
	}
}

func TestPNGSharedWithOriginal(t *testing.T) {
	for _, format := range []string{"avif", "webp"} {
		t.Run(format, func(t *testing.T) {
			data, err := os.ReadFile("testdata/alpha." + format)
			if err != nil {
				t.Fatal(err)
			}
			source := New(models.ImageFile{ID: "test", Type: "logo", Extension: format})
			calls := 0
			source.Fetch = func(context.Context, models.ImageFile, mediux.ImageQuality, string) (mediux.DownloadedImage, logging.LogErrorInfo) {
				calls++
				return mediux.DownloadedImage{Data: data, ContentType: "image/" + format, Quality: mediux.ImageQualityOriginal}, logging.LogErrorInfo{}
			}
			shared, mime, failure := source.Bytes(t.Context(), "Jellyfin", "Emby")
			if failure.Message != "" || mime != "image/png" {
				t.Fatalf("conversion: %s, %s", mime, failure.Message)
			}
			img, err := png.Decode(bytes.NewReader(shared))
			if err != nil {
				t.Fatal(err)
			}
			_, _, _, transparent := img.At(0, 0).RGBA()
			_, _, _, half := img.At(2, 2).RGBA()
			if img.Bounds() != image.Rect(0, 0, 4, 4) || transparent > 1024 || half < 31000 || half > 34000 {
				t.Fatalf("dimensions or alpha lost: %v %d %d", img.Bounds(), transparent, half)
			}
			original, mime, failure := source.Bytes(t.Context(), "Jellyfin")
			if failure.Message != "" || mime != "image/"+format || !bytes.Equal(original, data) {
				t.Fatal("Jellyfin did not get the original")
			}
			again, _, _ := source.Bytes(t.Context(), "Emby")
			if calls != 1 || &again[0] != &shared[0] {
				t.Fatal("download or conversion repeated")
			}
		})
	}
}

func TestAnimatedGIF(t *testing.T) {
	palette := color.Palette{color.White, color.Black}
	first := image.NewPaletted(image.Rect(0, 0, 4, 4), palette)
	second := image.NewPaletted(first.Bounds(), palette)
	second.SetColorIndex(0, 0, 1)
	var b bytes.Buffer
	if err := gif.EncodeAll(&b, &gif.GIF{Image: []*image.Paletted{first, second}, Delay: []int{5, 5}}); err != nil {
		t.Fatal(err)
	}
	source := &Image{download: mediux.DownloadedImage{Data: b.Bytes(), ContentType: "image/gif"}}
	data, _, _ := source.Bytes(t.Context(), "Plex")
	if !bytes.Equal(data, b.Bytes()) {
		t.Fatal("Plex GIF changed")
	}
	data, _, failure := source.Bytes(t.Context(), "Tofa")
	if failure.Message != "" {
		t.Fatal(failure.Message)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if r, _, _, _ := img.At(0, 0).RGBA(); r != 65535 {
		t.Error("did not use first frame")
	}
}

func TestSVGToPNG(t *testing.T) {
	svg := []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 40 20"><rect width="20" height="20" fill="red"/><text x="21" y="10" font-family="Arial" font-size="8">SVG</text></svg>`)
	data, err := toPNG(t.Context(), svg, "image/svg+xml", models.ImageFile{Width: 120, Height: 60})
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	r, _, _, _ := img.At(30, 30).RGBA()
	_, _, _, a := img.At(90, 50).RGBA()
	if img.Bounds() != image.Rect(0, 0, 120, 60) || r != 65535 || a != 0 {
		t.Fatalf("wrong SVG size or transparency: %v %d %d", img.Bounds(), r, a)
	}
	textVisible := false
	for y := 0; y < 30; y++ {
		for x := 62; x < 120; x++ {
			if _, _, _, a := img.At(x, y).RGBA(); a != 0 {
				textVisible = true
			}
		}
	}
	if !textVisible {
		t.Error("missing text when the SVG names a font that is not installed")
	}
	w, h, err := svgSize(svg, models.ImageFile{})
	if err != nil || w != 40 || h != 20 {
		t.Fatalf("invalid viewBox %d %d %v", w, h, err)
	}
	for _, invalid := range []string{`<svg width="99999" height="99999"/>`, `<svg width="100" height="100"><image href="external.png"/></svg>`, `<svg>`} {
		if _, err := toPNG(t.Context(), []byte(invalid), "image/svg+xml", models.ImageFile{}); err == nil {
			t.Errorf("accepted %s", invalid)
		}
	}
}

func TestImportMissingJPG(t *testing.T) {
	previous := config.Current.Mediux.DownloadQuality
	config.Current.Mediux.DownloadQuality = "optimized"
	t.Cleanup(func() { config.Current.Mediux.DownloadQuality = previous })
	source := New(models.ImageFile{ID: "test", Type: "poster", Extension: "avif"})
	data, err := os.ReadFile("testdata/alpha.avif")
	if err != nil {
		t.Fatal(err)
	}
	source.Fetch = func(context.Context, models.ImageFile, mediux.ImageQuality, string) (mediux.DownloadedImage, logging.LogErrorInfo) {
		return mediux.DownloadedImage{Data: data, ContentType: "image/avif", Quality: mediux.ImageQualityOriginal}, logging.LogErrorInfo{}
	}
	attempts := 0
	failure := source.Import(t.Context(), "Plex", func(remote Remote) logging.LogErrorInfo {
		attempts++
		if remote.URL == mediux.JPGImageURL(source.File) {
			return logging.LogErrorInfo{Message: "no JPG"}
		}
		if _, err := png.Decode(bytes.NewReader(remote.PNG)); err != nil {
			t.Fatal(err)
		}
		return logging.LogErrorInfo{}
	})
	if failure.Message != "" || attempts != 2 {
		t.Fatalf("attempts %d, error %v", attempts, failure)
	}
}

func TestDestinationsShareOneFetch(t *testing.T) {
	data, err := os.ReadFile("testdata/alpha.avif")
	if err != nil {
		t.Fatal(err)
	}
	source := New(models.ImageFile{ID: "test", Type: "poster", Extension: "avif"})
	var fetches atomic.Int32
	source.Fetch = func(context.Context, models.ImageFile, mediux.ImageQuality, string) (mediux.DownloadedImage, logging.LogErrorInfo) {
		fetches.Add(1)
		return mediux.DownloadedImage{Data: data, ContentType: "image/avif", Quality: mediux.ImageQualityOriginal}, logging.LogErrorInfo{}
	}
	var wg sync.WaitGroup
	for server, want := range map[string]string{"Emby": "image/png", "Jellyfin": "image/avif", "Silo": "image/png", "Tofa": "image/png"} {
		wg.Go(func() {
			if _, mime, failure := source.Bytes(t.Context(), server); failure.Message != "" || mime != want {
				t.Errorf("%s got %s: %s", server, mime, failure.Message)
			}
			if source.UploadedHash(server) == "" {
				t.Errorf("%s has no hash", server)
			}
		})
	}
	wg.Wait()
	if fetches.Load() != 1 {
		t.Errorf("fetched %d times, want once", fetches.Load())
	}
}

// Another media server can fetch the image while Plex tries the JPG
func TestImportMissingJPGFetchedMeanwhile(t *testing.T) {
	previous := config.Current.Mediux.DownloadQuality
	config.Current.Mediux.DownloadQuality = "optimized"
	t.Cleanup(func() { config.Current.Mediux.DownloadQuality = previous })
	data, err := os.ReadFile("testdata/alpha.avif")
	if err != nil {
		t.Fatal(err)
	}
	source := New(models.ImageFile{ID: "test", Type: "poster", Extension: "avif"})
	source.Fetch = func(context.Context, models.ImageFile, mediux.ImageQuality, string) (mediux.DownloadedImage, logging.LogErrorInfo) {
		return mediux.DownloadedImage{Data: data, ContentType: "image/avif", Quality: mediux.ImageQualityOriginal}, logging.LogErrorInfo{}
	}
	attempts := 0
	failure := source.Import(t.Context(), "Plex", func(remote Remote) logging.LogErrorInfo {
		attempts++
		if remote.URL == mediux.JPGImageURL(source.File) {
			_, _, _ = source.Bytes(t.Context(), "Jellyfin")
			return logging.LogErrorInfo{Message: "no JPG"}
		}
		return logging.LogErrorInfo{}
	})
	if failure.Message != "" || attempts != 2 {
		t.Fatalf("attempts %d, error %v", attempts, failure)
	}
}
