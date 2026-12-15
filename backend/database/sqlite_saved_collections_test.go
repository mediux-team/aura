package database

import (
	"aura/config"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestSavedCollections(t *testing.T) {
	db := openTestMediaDB(t)
	previousClient, previousPrefs := Client, config.Current.UserPreferences
	Client = db
	t.Cleanup(func() { Client, config.Current.UserPreferences = previousClient, previousPrefs })
	ctx := testContext()
	config.Current.UserPreferences.DefaultCollectionAutoDownload = true

	// The poster from one set, then the backdrop from another, before the TMDB ID is known
	dune := SavedCollection{LibraryTitle: "Movies", CollectionTitle: "Dune Collection", ImageType: "collection_poster", SetID: "1", SetCreator: "willtong93"}
	if Err := SaveCollectionImage(ctx, dune); Err.Message != "" {
		t.Fatal(Err.Message)
	}
	backdrop := dune
	backdrop.ImageType, backdrop.SetID, backdrop.CollectionTMDB_ID = "collection_backdrop", "2", "726871"
	if Err := SaveCollectionImage(ctx, backdrop); Err.Message != "" {
		t.Fatal(Err.Message)
	}
	saved, _ := ListSavedCollections(ctx)
	if len(saved) != 2 || saved[0].CollectionTMDB_ID != "726871" || saved[1].CollectionTMDB_ID != "726871" || !saved[0].AutoDownload {
		t.Fatalf("saved = %+v, want both images with the TMDB ID and Auto Download on", saved)
	}

	// Auto Download off is kept when a new poster replaces the old one
	if Err := SetSavedCollectionAutoDownload(ctx, "Movies", "726871", "Dune Collection", false); Err.Message != "" {
		t.Fatal(Err.Message)
	}
	poster := dune
	poster.SetID, poster.CollectionTMDB_ID = "3", "726871"
	if Err := SaveCollectionImage(ctx, poster); Err.Message != "" {
		t.Fatal(Err.Message)
	}
	saved, _ = ListSavedCollections(ctx)
	if len(saved) != 2 || saved[1].SetID != "3" || saved[1].AutoDownload {
		t.Errorf("saved = %+v, want set 3's poster with Auto Download still off", saved)
	}
	if types, _ := SavedCollectionImageTypes(ctx); len(types["3"]) != 1 || len(types["1"]) != 0 {
		t.Errorf("types = %v, want only set 3's poster and set 2's backdrop", types)
	}

	// Deleting many at once leaves the others
	for i, title := range []string{"Alien Collection", "Saw Collection"} {
		if Err := SaveCollectionImage(ctx, SavedCollection{LibraryTitle: "Movies", CollectionTitle: title, ImageType: "collection_poster", SetID: fmt.Sprint(10 + i)}); Err.Message != "" {
			t.Fatal(Err.Message)
		}
	}
	deleted, Err := DeleteSavedCollections(ctx, []SavedCollectionKey{{LibraryTitle: "Movies", CollectionTitle: "Alien Collection"}, {LibraryTitle: "Movies", CollectionTitle: "Saw Collection"}})
	if Err.Message != "" || deleted != 2 {
		t.Fatalf("deleted %d, %s", deleted, Err.Message)
	}
	if saved, _ = ListSavedCollections(ctx); len(saved) != 2 {
		t.Errorf("saved = %+v, want only Dune's images left", saved)
	}

	// The match, then deleting the collection
	if Err := SetSavedCollectionMatch(ctx, "Movies", "Dune Collection", "726871", "12345"); Err.Message != "" {
		t.Fatal(Err.Message)
	}
	if saved, _ = ListSavedCollections(ctx); saved[0].ServerRatingKey != "12345" {
		t.Errorf("rating key = %q", saved[0].ServerRatingKey)
	}
	if Err := DeleteSavedCollection(ctx, "Movies", "726871", "Dune Collection"); Err.Message != "" {
		t.Fatal(Err.Message)
	}
	if saved, _ = ListSavedCollections(ctx); len(saved) != 0 {
		t.Errorf("saved = %+v, want none", saved)
	}
}

func TestSaveEarlierCollectionImages(t *testing.T) {
	db := openTestMediaDB(t)
	ctx := testContext()
	day := time.Date(2026, 11, 26, 18, 0, 0, 0, time.UTC)
	add := func(set, types string, at time.Time) {
		exec(t, db.conn, `INSERT INTO DownloadEvents (tmdb_id, library_title, media_item_title, media_item_type, set_id, set_title, set_creator, source, kind, image_types, created_at)
VALUES ('', 'Movies', 'Alien Collection', 'collection', ?, 'Alien Collection Set', 'willtong93', 'download_window', 'download', ?, ?);`, set, types, at)
	}
	add("1", `{"collection_poster":1}`, day)
	add("1", `{"collection_backdrop":1}`, day)
	add("2", `{"collection_poster":1}`, day.Add(time.Hour)) // A newer poster from another set
	add("3", `{"poster":2}`, day)                           // Not a collection image

	if Err := saveEarlierCollectionImages(ctx, db.conn, false); Err.Message != "" {
		t.Fatal(Err.Message)
	}
	if n := count(t, db.conn, `SELECT COUNT(*) FROM SavedCollections;`); n != 2 {
		t.Errorf("saved = %d, want the backdrop from set 1 and the poster from set 2", n)
	}
	if n := count(t, db.conn, `SELECT COUNT(*) FROM SavedCollections WHERE image_type = 'collection_poster' AND set_id = '2' AND auto_download = 0;`); n != 1 {
		t.Error("the newer poster should be saved, with the default Auto Download")
	}

	// Dates written as text by the statistics read back
	exec(t, db.conn, `DELETE FROM SavedCollections;`)
	exec(t, db.conn, `UPDATE DownloadEvents SET created_at = '2026-11-26 18:44:21';`)
	if Err := saveEarlierCollectionImages(ctx, db.conn, true); Err.Message != "" {
		t.Fatal(Err.Message)
	}
	previousClient := Client
	Client = db
	t.Cleanup(func() { Client = previousClient })
	saved, Err := ListSavedCollections(ctx)
	if Err.Message != "" || len(saved) == 0 || !saved[0].LastDownloaded.Equal(time.Date(2026, 11, 26, 18, 44, 21, 0, time.UTC)) {
		t.Errorf("saved = %+v, %s, want the text date read back", saved, Err.Message)
	}
}

func TestSetSavedCollectionTypes(t *testing.T) {
	db := openTestMediaDB(t)
	previousClient := Client
	Client = db
	t.Cleanup(func() { Client = previousClient })
	ctx := testContext()

	day := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	for _, c := range []SavedCollection{
		{ImageType: "collection_poster", SetID: "1", ImageID: "p1"},
		{ImageType: "collection_backdrop", SetID: "1", ImageID: "b1"},
		{ImageType: "collection_logo", SetID: "2", ImageID: "l2"},
	} {
		c.LibraryTitle, c.CollectionTitle, c.CollectionTMDB_ID, c.LastDownloaded, c.ServerRatingKey = "Movies", "300 Collection", "125570", day, "55"
		if Err := SaveCollectionImage(ctx, c); Err.Message != "" {
			t.Fatal(Err.Message)
		}
	}
	SetSavedCollectionAutoDownload(ctx, "Movies", "125570", "300 Collection", false)

	// The backdrop is removed, the logo moves to set 1, and square art is added
	key := SavedCollectionKey{LibraryTitle: "Movies", CollectionTMDB_ID: "125570", CollectionTitle: "300 Collection"}
	added, Err := SetSavedCollectionTypes(ctx, key, []SavedCollectionPick{
		{ImageType: "collection_poster", SetID: "1"},
		{ImageType: "collection_logo", SetID: "1", SetTitle: "300 Collection Set", SetCreator: "xmoosex"},
		{ImageType: "collection_square_art", SetID: "1", SetTitle: "300 Collection Set", SetCreator: "xmoosex"},
	})
	if Err.Message != "" {
		t.Fatal(Err.Message)
	}
	if len(added) != 2 || added[0] != "collection_logo" || added[1] != "collection_square_art" {
		t.Errorf("added = %v, want the logo and square art", added)
	}
	saved, _ := ListSavedCollections(ctx)
	got := map[string]SavedCollection{}
	for _, c := range saved {
		got[c.ImageType] = c
	}
	if len(saved) != 3 || got["collection_poster"].ImageID != "p1" || !got["collection_poster"].LastDownloaded.Equal(day) {
		t.Errorf("saved = %+v, want the poster kept as it was", saved)
	}
	logo := got["collection_logo"]
	if logo.SetID != "1" || logo.ImageID != "" || !logo.LastDownloaded.IsZero() || logo.AutoDownload || logo.ServerRatingKey != "55" || logo.SetCreator != "xmoosex" {
		t.Errorf("logo = %+v, want set 1's logo not downloaded yet, with the collection's settings", logo)
	}

	if _, Err := SetSavedCollectionTypes(ctx, SavedCollectionKey{LibraryTitle: "Movies", CollectionTitle: "Missing"}, nil); Err.Message == "" {
		t.Error("a collection that isn't saved: no error")
	}
}

func TestRebuildSavedCollectionsTable(t *testing.T) {
	db := openTestMediaDB(t)
	previousClient := Client
	Client = db
	t.Cleanup(func() { Client = previousClient })
	ctx := testContext()

	// The table before logos and square art, with a saved poster
	exec(t, db.conn, `DROP TABLE SavedCollections;`)
	old := strings.Replace(savedCollectionsTableSQL, ",'collection_logo','collection_square_art'", "", 1)
	exec(t, db.conn, old)
	exec(t, db.conn, `INSERT INTO SavedCollections (library_title, collection_title, image_type, set_id, last_downloaded) VALUES ('Movies', '300 Collection', 'collection_poster', '1', ?);`, time.Now())
	logo := SavedCollection{LibraryTitle: "Movies", CollectionTitle: "300 Collection", ImageType: "collection_logo", SetID: "1"}
	if Err := SaveCollectionImage(ctx, logo); Err.Message == "" {
		t.Fatal("the old table took a logo")
	}

	if Err := RebuildSavedCollectionsTable(ctx, db.conn); Err.Message != "" {
		t.Fatal(Err.Message)
	}
	if Err := SaveCollectionImage(ctx, logo); Err.Message != "" {
		t.Fatal(Err.Message)
	}
	if n := count(t, db.conn, `SELECT COUNT(*) FROM SavedCollections;`); n != 2 {
		t.Errorf("saved = %d, want the poster kept and the logo", n)
	}
	if n := count(t, db.conn, `SELECT COUNT(*) FROM sqlite_master WHERE type = 'index' AND tbl_name = 'SavedCollections' AND name LIKE 'idx_savedcollections_%';`); n != 2 {
		t.Errorf("indexes = %d, want 2", n)
	}
}
