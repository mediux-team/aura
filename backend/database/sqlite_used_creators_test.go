package database

import (
	"maps"
	"slices"
	"strings"
	"testing"
)

func TestGetUsedCreators(t *testing.T) {
	db := openTestMediaDB(t)
	previous := Client
	t.Cleanup(func() { Client = previous })
	Client = db

	// Poster set 1 is saved, 2 isn't
	seedMediaItem(t, db.conn, "1", "Movies", "", "100", "movie", 1)
	exec(t, db.conn, `UPDATE PosterSets SET creator = 'SavedSet' WHERE id = 1;`)
	exec(t, db.conn, `INSERT INTO PosterSets (id, set_id, type, title, creator) VALUES (2, 2, 'movie', 'Not saved', 'nobody');`)
	exec(t, db.conn, `INSERT INTO SavedAssets (tmdb_id, library_title, item_type, asset_id, image_type, creator, modified, created, last_downloaded)
		VALUES ('1', 'Movies', 'movie', 'a', 'poster', 'Standalone', '2026-12-01', '2026-12-01', '2026-12-01');`)
	exec(t, db.conn, `INSERT INTO SavedCollections (library_title, collection_title, image_type, set_id, set_creator, last_downloaded)
		VALUES ('Movies', 'Spirit', 'collection_poster', '5', 'Collector', '2026-12-01');`)
	// A set that was replaced since still counts
	exec(t, db.conn, `INSERT INTO DownloadEvents (tmdb_id, library_title, set_creator, source, kind) VALUES
		('1', 'Movies', 'Before', 'download_window', 'download'), ('1', 'Movies', 'savedset', 'download_window', 'download'), ('1', 'Movies', '', 'download_window', 'download');`)

	used, Err := GetUsedCreators(testContext())
	if Err.Message != "" {
		t.Fatal(Err.Message)
	}
	if got := strings.Join(slices.Sorted(maps.Keys(used)), ","); got != "before,collector,savedset,standalone" {
		t.Errorf("used creators = %s", got)
	}
}
