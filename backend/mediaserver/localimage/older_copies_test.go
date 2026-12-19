package localimage

import (
	"bytes"
	"os"
	"path"
	"slices"
	"testing"
	"time"
)

// writeImage writes an image file, with aura's tag when tag isn't empty
func writeImage(t *testing.T, folder, name, tag string) string {
	t.Helper()
	filePath := path.Join(folder, name)
	body := "image bytes"
	if tag != "" {
		body += "\n" + tag
	}
	if err := os.WriteFile(filePath, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return filePath
}

func exists(filePath string) bool {
	_, err := os.Lstat(filePath)
	return err == nil
}

func TestSVGTag(t *testing.T) {
	file := path.Join(t.TempDir(), "logo.svg")
	if err := os.WriteFile(file, []byte("<svg/>"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := makeFileBytesUnique(file); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(file)
	if err != nil || !bytes.HasPrefix(data, []byte("<svg/><!--\naura:")) || !bytes.HasSuffix(data, []byte("-->")) {
		t.Fatalf("invalid SVG %q %v", data, err)
	}
	if _, ok := savedAt(file); !ok {
		t.Fatal("SVG tag missing")
	}
}

func TestSavedAt(t *testing.T) {
	folder := t.TempDir()
	tagged := writeImage(t, folder, "poster.jpg", "aura:20261217T093000.123456789Z:0a1b2c3d4e5f")
	if at, found := savedAt(tagged); !found || !at.Equal(time.Date(2026, 12, 17, 9, 30, 0, 123456789, time.UTC)) {
		t.Errorf("tagged = %v, %v", at, found)
	}
	// Older versions wrote AURA
	if _, found := savedAt(writeImage(t, folder, "logo.png", "AURA:20261001T120000.000000000Z:abcdefabcdef")); !found {
		t.Error("AURA tag not found")
	}
	// A file aura didn't save, one with the tag in the middle, and a link aren't aura's
	if _, found := savedAt(writeImage(t, folder, "user.jpg", "")); found {
		t.Error("untagged file found")
	}
	middle := path.Join(folder, "middle.jpg")
	_ = os.WriteFile(middle, []byte("\naura:20261217T093000.000000000Z:0a1b2c3d4e5f\nmore bytes"), 0o644)
	if _, found := savedAt(middle); found {
		t.Error("tag in the middle found")
	}
	link := path.Join(folder, "link.jpg")
	if err := os.Symlink(tagged, link); err == nil {
		if _, found := savedAt(link); found {
			t.Error("link found")
		}
	}
	// An image written and tagged like a save is aura's
	saved := writeImage(t, folder, "backdrop.jpg", "")
	if err := makeFileBytesUnique(saved); err != nil {
		t.Fatal(err)
	}
	if _, found := savedAt(saved); !found {
		t.Error("makeFileBytesUnique tag not found")
	}
}

func TestRemoveOlderCopies(t *testing.T) {
	folder := t.TempDir()
	saved := writeImage(t, folder, "poster.png", "aura:20261217T120000.000000000Z:000000000001")
	olderJPG := writeImage(t, folder, "poster.jpg", "aura:20261216T120000.000000000Z:000000000002")
	olderWEBP := writeImage(t, folder, "poster.WEBP", "AURA:20261001T120000.000000000Z:000000000003")
	userJPEG := writeImage(t, folder, "poster.jpeg", "")                                               // The user's own
	newer := writeImage(t, folder, "poster.gif", "aura:20261218T120000.000000000Z:000000000004")       // Saved after this one
	otherName := writeImage(t, folder, "poster-2.jpg", "aura:20261216T120000.000000000Z:000000000005") // Another name
	nfo := writeImage(t, folder, "poster.nfo", "aura:20261216T120000.000000000Z:000000000006")         // Not an image
	other := writeImage(t, folder, "logo.jpg", "aura:20261216T120000.000000000Z:000000000007")

	removed, failed := removeOlderCopies(saved)
	slices.Sort(removed)
	if want := []string{olderWEBP, olderJPG}; !slices.Equal(removed, want) || len(failed) != 0 {
		t.Errorf("removed %v, failed %v, want %v", removed, failed, want)
	}
	for _, kept := range []string{saved, userJPEG, newer, otherName, nfo, other} {
		if !exists(kept) {
			t.Errorf("%s was removed", path.Base(kept))
		}
	}
	for _, gone := range []string{olderJPG, olderWEBP} {
		if exists(gone) {
			t.Errorf("%s wasn't removed", path.Base(gone))
		}
	}

	// A saved file without aura's tag removes nothing
	untagged := writeImage(t, folder, "square.png", "")
	older := writeImage(t, folder, "square.jpg", "aura:20261216T120000.000000000Z:000000000008")
	if removed, _ := removeOlderCopies(untagged); len(removed) != 0 || !exists(older) {
		t.Errorf("untagged save removed %v", removed)
	}
}

func TestCleanUpInBackground(t *testing.T) {
	ran := false
	previous := runInBackground
	t.Cleanup(func() { runInBackground = previous })
	runInBackground = func(fn func()) { ran = true; fn() }

	folder := t.TempDir()
	older := writeImage(t, folder, "season01-poster.jpg", "aura:20261216T120000.000000000Z:000000000001")
	saved := writeImage(t, folder, "season01-poster.png", "aura:20261217T120000.000000000Z:000000000002")
	cleanUpInBackground(saved, nil, "")
	if !ran || exists(older) || !exists(saved) {
		t.Errorf("ran %v, older there %v", ran, exists(older))
	}
}
