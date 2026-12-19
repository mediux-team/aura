package silo

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"
)

func TestFitItemPNG(t *testing.T) {
	if maxItemUploadBytes != 10*1024*1024 {
		t.Fatal("Silo accepts image files up to 10 MiB")
	}
	img := image.NewNRGBA(image.Rect(0, 0, 64, 64))
	img.SetNRGBA(20, 30, color.NRGBA{R: 220, G: 75, B: 115, A: 128})
	var original bytes.Buffer
	encoder := png.Encoder{CompressionLevel: png.NoCompression}
	if err := encoder.Encode(&original, img); err != nil {
		t.Fatal(err)
	}
	atLimit, err := fitItemPNG(original.Bytes(), original.Len())
	if err != nil || !bytes.Equal(atLimit, original.Bytes()) {
		t.Fatalf("PNG at the limit should pass unchanged: %v", err)
	}

	// Use a smaller limit to exercise both outcomes without a 10 MiB fixture.
	data, err := fitItemPNG(original.Bytes(), 1024)
	if err != nil || len(data) > 1024 {
		t.Fatalf("expected a smaller upload, got %d bytes: %v", len(data), err)
	}
	decoded, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if decoded.Bounds() != img.Bounds() {
		t.Fatalf("dimensions changed: %v", decoded.Bounds())
	}
	if got, ok := decoded.(*image.NRGBA); !ok || !bytes.Equal(got.Pix, img.Pix) {
		t.Fatal("recompression changed the colors or transparency")
	}
	if data, err := fitItemPNG(original.Bytes(), 1); data != nil || err == nil || !strings.Contains(err.Error(), "upload limit") {
		t.Fatalf("want a size error when lossless compression cannot fit the file, got %d bytes, %v", len(data), err)
	}
}
