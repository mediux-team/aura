package database

import "testing"

func TestGetAllMediaItemsWithFlagsLastSeenAt(t *testing.T) {
	db := &SQliteDB{conn: openTestDB(t)}
	if Err := db.CreateTables(testContext()); Err.Message != "" {
		t.Fatalf("CreateTables: %s", Err.Message)
	}
	if _, err := db.conn.Exec(`
		INSERT INTO MediaItems (tmdb_id, library_title, edition, rating_key, type, title, year, on_server, first_seen_at, last_seen_at)
		VALUES ('1', 'Movies', '', 'k1', 'movie', 'Seen', 2020, 1, 100, 200),
		       ('2', 'Movies', '', 'k2', 'movie', 'Gone', 2021, 0, 100, 150);`); err != nil {
		t.Fatal(err)
	}

	items, Err := db.GetAllMediaItemsWithFlags(testContext())
	if Err.Message != "" {
		t.Fatal(Err.Message)
	}
	got := map[string]MediaItemWithFlags{}
	for _, item := range items {
		got[item.TMDB_ID] = item
	}
	// When each was last seen, and whether it's on the server
	if got["1"].LastSeenAt != 200 || !got["1"].OnServer || got["2"].LastSeenAt != 150 || got["2"].OnServer {
		t.Errorf("items = %+v", items)
	}
}
