package database

import (
	"aura/config"
	"aura/models"
	"testing"
	"time"
)

func TestChangedImages(t *testing.T) {
	db := openTestMediaDB(t)
	previousClient, previousServers, previousApply := Client, config.Current.MediaServers, config.Current.UserPreferences.ApplyImages
	Client = db
	t.Cleanup(func() {
		Client, config.Current.MediaServers, config.Current.UserPreferences.ApplyImages = previousClient, previousServers, previousApply
	})
	config.Current.UserPreferences.ApplyImages = true
	config.Current.MediaServers = []config.Config_MediaServer{
		{ID: "a", Name: "Plex", Enabled: true}, {ID: "b", Name: "Emby", Enabled: true}, {ID: "off", Name: "Old Emby"},
	}
	ctx := testContext()

	image := func(imageType string) models.ImageFile {
		return models.ImageFile{ID: imageType, Type: imageType, Modified: time.Now()}
	}
	items := map[string]models.MediaItem{}
	for id, title := range map[string]string{"1": "Dune", "2": "Alien", "3": "Heat"} {
		items[id] = models.MediaItem{TMDB_ID: id, LibraryTitle: "Movies", RatingKey: id, Type: "movie", Title: title, Year: 2020, Movie: &models.MediaItemMovie{}}
		set := models.DBPosterSetDetail{
			PosterSet: models.PosterSet{BaseSetInfo: models.BaseSetInfo{ID: "set" + id, Type: "movie", Title: title, Creator: "creator"},
				Images: []models.ImageFile{image("poster"), image("backdrop"), image("logo")}},
			LastDownloaded: time.Now(), SelectedTypes: models.SelectedTypes{Poster: true, Backdrop: true},
		}
		if Err := db.UpsertSavedItem(ctx, models.DBSavedItem{MediaItem: items[id], PosterSets: []models.DBPosterSetDetail{set}}); Err.Message != "" {
			t.Fatal(Err.Message)
		}
	}
	// A standalone image has Alien's poster
	if Err := SaveAsset(ctx, items["2"], models.QueuedAsset{StandaloneAsset: models.StandaloneAsset{ImageFile: image("poster")}}, time.Now()); Err.Message != "" {
		t.Fatal(Err.Message)
	}

	change := func(tmdbID, imageType, server, to string) {
		t.Helper()
		row := AppliedImage{TMDB_ID: tmdbID, LibraryTitle: "Movies", ImageType: imageType, ServerID: server, ImageID: imageType, ServerImageID: "saved", PictureHash: "hash", SavedAt: 10}
		if Err := SaveAppliedImages(ctx, []AppliedImage{row}); Err.Message != "" {
			t.Fatal(Err.Message)
		}
		changed := row
		changed.ChangedAt, changed.ChangedTo = 30, to
		if to == "" {
			changed.ChangedAt = 0
		}
		if Err := SaveCheckedImages(ctx, []CheckedImage{{AppliedImage: changed, Before: row}}); Err.Message != "" {
			t.Fatal(Err.Message)
		}
	}
	change("1", "poster", "a", "other")
	change("1", "poster", "b", "other")
	change("1", "backdrop", "a", "")      // Not changed
	change("1", "logo", "a", "other")     // Not selected
	change("2", "poster", "a", "other")   // The standalone image
	change("3", "poster", "off", "other") // A media server that's turned off

	list := func() []string {
		t.Helper()
		images, Err := ListChangedImages(ctx)
		if Err.Message != "" {
			t.Fatal(Err.Message)
		}
		found := []string{}
		for _, c := range images {
			line := c.TMDB_ID + " " + c.Type + " " + c.ServerName
			if c.Standalone {
				line += " standalone"
			}
			if c.ChangedAt.Unix() != 30 {
				t.Errorf("%s changed at %s", line, c.ChangedAt)
			}
			found = append(found, line)
		}
		return found
	}
	same := func(got, want []string) {
		t.Helper()
		if len(got) != len(want) {
			t.Fatalf("changed = %v, want %v", got, want)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("changed = %v, want %v", got, want)
			}
		}
	}
	titles := func() []string {
		t.Helper()
		out, Err := db.GetAllSavedSets(ctx, models.DBFilter{ChangedOnly: true, ItemsPerPage: -1})
		if Err.Message != "" || out.Total != len(out.Items) {
			t.Fatalf("total = %d of %d, %s", len(out.Items), out.Total, Err.Message)
		}
		found := []string{}
		for _, item := range out.Items {
			found = append(found, item.MediaItem.Title)
		}
		return found
	}
	same(list(), []string{"1 poster Plex", "1 poster Emby", "2 poster Plex standalone"})
	same(titles(), []string{"Dune"})

	// Keeping Emby's image leaves Plex's
	images, _ := ListChangedImages(ctx)
	if Err := KeepChangedImages(ctx, images[1:2]); Err.Message != "" {
		t.Fatal(Err.Message)
	}
	same(list(), []string{"1 poster Plex", "2 poster Plex standalone"})
	kept, _ := ListAppliedImages(ctx, "b")
	if len(kept) != 1 || kept[0].ServerImageID != "other" || kept[0].PictureHash != "" || kept[0].ChangedTo != "" {
		t.Errorf("kept = %+v, want the current image without a hash", kept)
	}
	if Err := KeepChangedImages(ctx, images[:1]); Err.Message != "" {
		t.Fatal(Err.Message)
	}
	same(titles(), []string{})

	// It shows again when the image changes once more
	again := kept[0]
	again.ChangedAt, again.ChangedTo = 30, "third"
	if Err := SaveCheckedImages(ctx, []CheckedImage{{AppliedImage: again, Before: kept[0]}}); Err.Message != "" {
		t.Fatal(Err.Message)
	}
	same(titles(), []string{"Dune"})
}
