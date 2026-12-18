package localimage

import (
	"path"
	"slices"
	"testing"
)

func TestNewTitlecardName(t *testing.T) {
	vars := map[string]string{"EpisodeFileName": episodeFileName, "SeasonNumber": "01", "EpisodeNumber": "05"}
	folder := "/tv/Show/Season 01"
	cases := []struct {
		template string
		want     titlecardName
		found    bool
	}{
		{"{{EpisodeFileName}}-thumb", titlecardName{Prefix: "", Suffix: "-thumb", EpisodeFolder: folder}, true},
		{"thumb-{{EpisodeFileName}}", titlecardName{Prefix: "thumb-", Suffix: "", EpisodeFolder: folder}, true},
		{"S{{SeasonNumber}}E{{EpisodeNumber}}", titlecardName{}, false},     // Not from the episode file
		{"{{EpisodeFileName}}/thumb", titlecardName{}, false},               // The episode file name is a folder
		{"{{EpisodeFileName}}-{{EpisodeFileName}}", titlecardName{}, false}, // Twice
		{"thumbs/{{EpisodeFileName}}-thumb", titlecardName{}, false},        // Another folder than the saved titlecard's
	}
	for _, c := range cases {
		marked := templatedPath(c.template, folder, "", vars, ".jpg")
		got, found := newTitlecardName(marked, folder, folder)
		if found != c.found || got != c.want {
			t.Errorf("%s: got %+v %v, want %+v %v", c.template, got, found, c.want, c.found)
		}
	}
}

func TestTitlecardReplacedBy(t *testing.T) {
	name := titlecardName{Suffix: "-thumb"}
	stems := []string{"Show - S01E05 - Bluray-2160p", "Show - S01E06 - WEBDL-1080p"}
	cases := map[string]string{
		"Show - S01E05 - WEBDL-1080p-thumb.jpg":  "Show - S01E05 - Bluray-2160p", // Its episode file was replaced
		"Show - S01E05 - Bluray-2160p-thumb.png": "",                             // Its episode file is there
		"Show - S01E07 - WEBDL-1080p-thumb.jpg":  "",                             // No episode file for S01E07, it may only be gone for now
		"Show - 1x05 - WEBDL-1080p-thumb.jpg":    "",                             // No season and episode in the name
		"Show - S01E05 - WEBDL-1080p.jpg":        "",                             // Not a titlecard name
		"Show - S01E05 - WEBDL-1080p-thumb.nfo":  "",                             // Not an image
		"-thumb.jpg":                             "",
	}
	for imageName, want := range cases {
		if got := name.replacedBy(imageName, stems); got != want {
			t.Errorf("%s: replaced by %q, want %q", imageName, got, want)
		}
	}
	// Season and episode numbers match without their leading zeros
	if got := name.replacedBy("show.s1e5.720p-thumb.jpg", []string{"Show.S01E05.1080p"}); got != "Show.S01E05.1080p" {
		t.Errorf("s1e5 replaced by %q", got)
	}
}

func TestRemoveOldTitlecards(t *testing.T) {
	folder := t.TempDir()
	writeImage(t, folder, "Show - S01E05 - Bluray-2160p.mkv", "")
	writeImage(t, folder, "Show - S01E06 - WEBDL-1080p.mkv", "")
	saved := writeImage(t, folder, "Show - S01E05 - Bluray-2160p-thumb.jpg", "aura:20261217T120000.000000000Z:000000000001")
	old := writeImage(t, folder, "Show - S01E05 - WEBDL-1080p-thumb.png", "aura:20261216T120000.000000000Z:000000000002")
	usersOwn := writeImage(t, folder, "Show - S01E05 - HDTV-720p-thumb.jpg", "")
	otherEpisode := writeImage(t, folder, "Show - S01E06 - HDTV-720p-thumb.jpg", "aura:20261216T120000.000000000Z:000000000003")
	gone := writeImage(t, folder, "Show - S01E07 - WEBDL-1080p-thumb.jpg", "aura:20261216T120000.000000000Z:000000000004")
	name := titlecardName{Suffix: "-thumb", EpisodeFolder: folder}

	removed, failed := removeOldTitlecards(saved, name, "Show - S01E05 - Bluray-2160p")
	if !slices.Equal(removed, []string{old}) || len(failed) != 0 {
		t.Errorf("removed %v, failed %v", removed, failed)
	}
	// S01E06's old titlecard is removed when S01E06's titlecard is saved, S01E07's episode file may come back
	for _, kept := range []string{saved, usersOwn, otherEpisode, gone} {
		if !exists(kept) {
			t.Errorf("%s was removed", path.Base(kept))
		}
	}

	// An episode folder aura can't see, or without the saved titlecard's episode file, removes nothing
	other := writeImage(t, folder, "Show - S01E06 - SDTV-thumb.jpg", "aura:20261216T120000.000000000Z:000000000005")
	for _, n := range []titlecardName{{Suffix: "-thumb", EpisodeFolder: path.Join(folder, "missing")}, name} {
		if removed, _ := removeOldTitlecards(saved, n, "Show - S01E05 - Remux"); len(removed) != 0 || !exists(other) {
			t.Errorf("%s: removed %v", n.EpisodeFolder, removed)
		}
	}
}

func TestCleanUpInBackgroundTitlecards(t *testing.T) {
	previous := runInBackground
	t.Cleanup(func() { runInBackground = previous })
	runInBackground = func(fn func()) { fn() }

	folder := t.TempDir()
	writeImage(t, folder, "Show - S02E01 - Bluray.mkv", "")
	olderCopy := writeImage(t, folder, "Show - S02E01 - Bluray-thumb.jpg", "aura:20261216T120000.000000000Z:000000000001")
	oldTitlecard := writeImage(t, folder, "Show - S02E01 - WEBDL-thumb.jpg", "aura:20261216T120000.000000000Z:000000000002")
	saved := writeImage(t, folder, "Show - S02E01 - Bluray-thumb.png", "aura:20261217T120000.000000000Z:000000000003")
	cleanUpInBackground(saved, &titlecardName{Suffix: "-thumb", EpisodeFolder: folder}, "Show - S02E01 - Bluray")
	if exists(olderCopy) || exists(oldTitlecard) || !exists(saved) {
		t.Errorf("older copy there %v, old titlecard there %v", exists(olderCopy), exists(oldTitlecard))
	}
}
