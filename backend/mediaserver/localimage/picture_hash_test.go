package localimage

import (
	"crypto/sha1"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPictureHash(t *testing.T) {
	for name, picture := range map[string]string{"poster.jpg": "a picture", "poster.png": "png", "logo.svg": "<svg/>"} {
		sum := sha1.Sum([]byte(picture))
		want := hex.EncodeToString(sum[:])
		if got := PictureHash([]byte(picture)); got != want {
			t.Errorf("%s without a tag = %s, want %s", name, got, want)
		}

		// The same picture after aura saved it
		filePath := filepath.Join(t.TempDir(), name)
		if err := os.WriteFile(filePath, []byte(picture), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := makeFileBytesUnique(filePath); err != nil {
			t.Fatal(err)
		}
		saved, _ := os.ReadFile(filePath)
		if got := PictureHash(saved); got != want {
			t.Errorf("%s with aura's tag = %s, want %s", name, got, want)
		}
		if got := PictureHash(append([]byte("another "), saved...)); got == want {
			t.Errorf("a different %s has the same hash", name)
		}
	}
	if got, want := PictureHash([]byte("<svg/><!-- mine -->")), PictureHash([]byte("<svg/>")); got == want {
		t.Error("a comment that isn't aura's was left out")
	}
}

func TestPictureID(t *testing.T) {
	id := func(file string) string {
		return PictureID([]byte(file[max(len(file)-PictureEndSize, 0):]), int64(len(file)))
	}
	const tag = "\naura:20261224T093000.000000000Z:0a1b2c3d4e5f"
	for _, picture := range []string{"small", strings.Repeat("a", 4096), strings.Repeat("large", 2000)} {
		if id(picture) != id(picture+tag) || id(picture) != id(picture+"<!--"+tag+"-->") {
			t.Errorf("%d bytes: aura's tag changes the ID", len(picture))
		}
		if id(picture) == id(picture+"b") || id("b"+picture) == id(picture) {
			t.Errorf("%d bytes: another picture has the same ID", len(picture))
		}
	}
}
