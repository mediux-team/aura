package database

import "testing"

func TestListSavedImages(t *testing.T) {
	db := openTestMediaDB(t)
	previousClient := Client
	Client = db
	t.Cleanup(func() { Client = previousClient })
	ctx := testContext()
	seedMediaItem(t, db.conn, "1", "Movies", "", "100", "movie")
	for i, set := range []string{"old", "new"} {
		exec(t, db.conn, `INSERT INTO PosterSets (id, set_id, type, title, creator) VALUES (?, ?, 'movie', 'Set', 'creator');`, i+1, set)
		exec(t, db.conn, `INSERT INTO SavedItems (tmdb_id, library_title, edition, poster_set_id, poster_selected, backdrop_selected, season_poster_selected, titlecard_selected, autodownload, auto_add_new_collection_items, last_downloaded)
			VALUES ('1', 'Movies', '', ?, 1, 0, 0, 0, 0, 0, ?);`, i+1, "2026-0"+string(rune('1'+i))+"-01 00:00:00")
		for _, imageType := range []string{"poster", "backdrop"} {
			exec(t, db.conn, `INSERT INTO ImageFiles (poster_set_id, item_tmdb_id, image_id, image_type, image_last_updated, image_extension) VALUES (?, '1', ?, ?, '2026-01-01 00:00:00', 'jpg');`, i+1, set+" "+imageType, imageType)
		}
	}

	// One poster, of the set downloaded last. The backdrop isn't selected.
	images, Err := ListSavedImages(ctx)
	if Err.Message != "" {
		t.Fatal(Err.Message)
	}
	if len(images) != 1 || images[0].Image.ID != "new poster" || images[0].Image.Extension != "jpg" || images[0].Item.Type != "movie" {
		t.Fatalf("images = %+v, want the newest set's poster", images)
	}
}

func TestSaveCheckedImagesKeepsADownload(t *testing.T) {
	db := openTestMediaDB(t)
	previousClient := Client
	Client = db
	t.Cleanup(func() { Client = previousClient })
	ctx := testContext()

	read := AppliedImage{TMDB_ID: "1", LibraryTitle: "Movies", ImageType: "poster", ServerID: "plex", ImageID: "a", ServerImageID: "old", SavedAt: 10}
	downloaded := read
	downloaded.ImageID, downloaded.ServerImageID, downloaded.SavedAt, downloaded.FromDownload = "b", "new", 20, true
	if Err := SaveAppliedImages(ctx, []AppliedImage{downloaded}); Err.Message != "" {
		t.Fatal(Err.Message)
	}
	changed := read
	changed.ChangedAt, changed.ChangedTo = 30, "new"
	// The check read the old row, and another check had none
	if Err := SaveCheckedImages(ctx, []CheckedImage{{AppliedImage: changed, Before: read}, {AppliedImage: read, New: true}}); Err.Message != "" {
		t.Fatal(Err.Message)
	}
	saved, _ := ListAppliedImages(ctx, "plex")
	if len(saved) != 1 || saved[0] != downloaded {
		t.Errorf("saved = %+v, want what the download saved", saved)
	}

	changed = downloaded
	changed.ChangedAt, changed.ChangedTo = 30, "other"
	if Err := SaveCheckedImages(ctx, []CheckedImage{{AppliedImage: changed, Before: downloaded}}); Err.Message != "" {
		t.Fatal(Err.Message)
	}
	if saved, _ = ListAppliedImages(ctx, "plex"); saved[0].ChangedTo != "other" {
		t.Errorf("saved = %+v, want it changed", saved)
	}
	if servers, _ := ListAppliedImageServers(ctx); len(servers) != 1 || servers[0] != "plex" {
		t.Errorf("servers = %v", servers)
	}
}
