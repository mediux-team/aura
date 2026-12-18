package localimage

import (
	"aura/config"
	"context"
	"os"
	"path"
	"slices"
	"testing"
)

const (
	tagOld = "aura:20261216T120000.000000000Z:000000000001"
	tagNew = "aura:20261217T120000.000000000Z:000000000002"
)

func mkdir(t *testing.T, parts ...string) string {
	t.Helper()
	folder := path.Join(parts...)
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	return folder
}

// names are the duplicates' root, folder, name, reason and replaced by
func names(found []DuplicateImage) []string {
	out := []string{}
	for _, image := range found {
		out = append(out, image.Root+"|"+image.Folder+"|"+image.Name+"|"+image.Reason+"|"+image.ReplacedBy)
	}
	return out
}

func TestScanForDuplicates(t *testing.T) {
	library := t.TempDir()
	movie := mkdir(t, library, "Movie (2020)")
	old := writeImage(t, movie, "poster.jpg", tagOld)
	writeImage(t, movie, "poster.png", tagNew)
	writeImage(t, movie, "logo.jpg", "") // The user's own
	writeImage(t, movie, "logo.png", tagNew)
	writeImage(t, movie, "backdrop.jpg", tagOld)
	hidden := mkdir(t, movie, ".grab")
	writeImage(t, hidden, "poster.jpg", tagOld)
	writeImage(t, hidden, "poster.png", tagNew)

	season := mkdir(t, library, "Show", "Season 01")
	writeImage(t, season, "Show - S01E01 - Bluray.mkv", "")
	writeImage(t, season, "Show - S01E01 - Bluray-thumb.jpg", tagNew)
	writeImage(t, season, "Show - S01E01 - WEBDL-thumb.jpg", tagOld) // Replaced episode file
	writeImage(t, season, "Show - S01E02 - WEBDL-thumb.jpg", tagOld) // Episode file gone, nothing replaced it

	// A link to another folder isn't followed
	elsewhere := t.TempDir()
	writeImage(t, elsewhere, "poster.jpg", tagOld)
	writeImage(t, elsewhere, "poster.png", tagNew)
	_ = os.Symlink(elsewhere, path.Join(library, "Linked"))

	roots := []scanRoot{{Label: "Movies", Folder: library}, {Label: "Inside", Folder: movie}, {Label: "Missing", Folder: path.Join(library, "missing")}}
	found, folders, unreadable, err := scanForDuplicates(context.Background(), roots, &titlecardName{Suffix: "-thumb"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"Movies|Movie (2020)|poster.jpg|older_copy|poster.png",
		"Movies|Show/Season 01|Show - S01E01 - WEBDL-thumb.jpg|old_titlecard|Show - S01E01 - Bluray",
	}
	if got := names(found); !slices.Equal(got, want) {
		t.Errorf("found %v, want %v", got, want)
	}
	if found[0].Path != old || found[0].Size == 0 || found[0].SavedAt == 0 {
		t.Errorf("first = %+v", found[0])
	}
	// The library, the movie, the show and its season, the folder inside a library only once
	if folders != 4 || !slices.Equal(unreadable, []string{path.Join(library, "missing")}) {
		t.Errorf("folders %d, unreadable %v", folders, unreadable)
	}

	// A cancelled scan stops
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, _, err := scanForDuplicates(ctx, roots, nil, nil); err == nil {
		t.Error("cancelled scan didn't stop")
	}
}

func TestScanForDuplicatesInPath(t *testing.T) {
	media := t.TempDir()
	episodes := mkdir(t, media, "tv", "Show", "Season 01")
	writeImage(t, episodes, "Show - S01E01 - Bluray.mkv", "")

	savePath := t.TempDir()
	titlecards := mkdir(t, savePath, "tv", "Show", "Season 01")
	writeImage(t, titlecards, "Show - S01E01 - Bluray-thumb.jpg", tagNew)
	writeImage(t, titlecards, "Show - S01E01 - WEBDL-thumb.jpg", tagOld)
	collection := mkdir(t, savePath, "movies", "Alien Collection")
	writeImage(t, collection, "collection-poster.jpg", tagOld)
	writeImage(t, collection, "collection-poster.webp", tagNew)

	roots := []scanRoot{{Folder: savePath, Mirror: true, LibraryPaths: []string{path.Join(media, "tv"), path.Join(media, "movies")}}}
	found, _, _, err := scanForDuplicates(context.Background(), roots, &titlecardName{Suffix: "-thumb"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"movies|Alien Collection|collection-poster.jpg|older_copy|collection-poster.webp",
		"tv|Show/Season 01|Show - S01E01 - WEBDL-thumb.jpg|old_titlecard|Show - S01E01 - Bluray",
	}
	if got := names(found); !slices.Equal(got, want) {
		t.Errorf("found %v, want %v", got, want)
	}
	if found[1].titlecard.EpisodeFolder != episodes {
		t.Errorf("episode folder = %q", found[1].titlecard.EpisodeFolder)
	}
}

func TestTitlecardNameForScan(t *testing.T) {
	previous := config.Current.Images.SaveImagesLocally.NameTemplates.Titlecard
	t.Cleanup(func() { config.Current.Images.SaveImagesLocally.NameTemplates.Titlecard = previous })
	cases := map[string]*titlecardName{
		"":                                    {Suffix: "-thumb"}, // The standard name
		"thumb-{{EpisodeFileName}}":           {Prefix: "thumb-"},
		"S{{SeasonNumber}}E{{EpisodeNumber}}": nil,
		"{{EpisodeFileName}}-{{Title}}":       nil,
		"thumbs/{{EpisodeFileName}}":          nil,
	}
	for template, want := range cases {
		config.Current.Images.SaveImagesLocally.NameTemplates.Titlecard = template
		got := titlecardNameForScan()
		if (got == nil) != (want == nil) || (got != nil && *got != *want) {
			t.Errorf("%q: got %+v, want %+v", template, got, want)
		}
	}
}

func TestRemoveDuplicates(t *testing.T) {
	t.Cleanup(func() {
		duplicates.Lock()
		duplicates.images = nil
		duplicates.Unlock()
	})
	library := t.TempDir()
	movie := mkdir(t, library, "Movie (2020)")
	poster := writeImage(t, movie, "poster.jpg", tagOld)
	writeImage(t, movie, "poster.png", tagNew)
	logo := writeImage(t, movie, "logo.jpg", tagOld)
	newerLogo := writeImage(t, movie, "logo.png", tagNew)
	backdrop := writeImage(t, movie, "backdrop.jpg", tagOld)
	writeImage(t, movie, "backdrop.png", tagNew)
	season := mkdir(t, library, "Show", "Season 01")
	writeImage(t, season, "Show - S01E01 - Bluray.mkv", "")
	titlecard := writeImage(t, season, "Show - S01E01 - WEBDL-thumb.jpg", tagOld)

	found, _, _, _ := scanForDuplicates(context.Background(), []scanRoot{{Label: "Movies", Folder: library}}, &titlecardName{Suffix: "-thumb"}, nil)
	duplicates.Lock()
	duplicates.images = found
	duplicates.Unlock()
	if len(found) != 4 {
		t.Fatalf("found %v", names(found))
	}

	// Since the scan: the newer logo is gone, the user replaced the backdrop with their own, the old episode file is back
	_ = os.Remove(newerLogo)
	_ = os.WriteFile(backdrop, []byte("the user's backdrop"), 0o644)
	writeImage(t, season, "Show - S01E01 - WEBDL.mkv", "")
	notListed := writeImage(t, movie, "square.jpg", tagOld)

	result, Err := RemoveDuplicates(context.Background(), []string{poster, logo, backdrop, titlecard, notListed})
	if Err.Message != "" {
		t.Fatal(Err.Message)
	}
	if !slices.Equal(result.Removed, []string{poster}) || result.Freed == 0 || len(result.Skipped) != 4 || len(result.Failed) != 0 {
		t.Errorf("result %+v", result)
	}
	for _, kept := range []string{logo, backdrop, titlecard, notListed} {
		if !exists(kept) {
			t.Errorf("%s was removed", path.Base(kept))
		}
	}
	if exists(poster) {
		t.Error("poster.jpg wasn't removed")
	}
	// The removed one is left out of the duplicates
	if got := GetDuplicates(); len(got.Images) != 3 {
		t.Errorf("duplicates left %v", names(got.Images))
	}
}
