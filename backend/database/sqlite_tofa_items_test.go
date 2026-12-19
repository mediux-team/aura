package database

import "testing"

func TestTofaItems(t *testing.T) {
	db := openTestMediaDB(t)
	previousClient := Client
	t.Cleanup(func() { Client = previousClient })
	Client = db
	ctx := testContext()

	// Nothing saved yet
	if revision, items, Err := GetTofaItems(ctx, "tofa-1"); Err.Message != "" || revision != 0 || len(items) != 0 {
		t.Fatalf("empty = %d %+v %s", revision, items, Err.Message)
	}

	dune := TofaItem{MediaID: "m1", LibraryID: "lib", TMDB_ID: "438631", IMDB_ID: "tt1160419", IMDBRating: 8, RottenTomatoesScore: 83, ContentRating: "PG-13", AddedAt: 100, UpdatedAt: 200}
	show := TofaItem{MediaID: "s1", LibraryID: "lib-shows", TMDB_ID: "94997", TVDB_ID: "371572", SeasonCount: 2, EpisodeCount: 3}
	for _, step := range []struct {
		server string
		items  []TofaItem
	}{{"tofa-1", []TofaItem{dune, show}}, {"tofa-2", []TofaItem{dune}}} {
		if Err := SyncTofaItems(ctx, step.server, 10, nil, true); Err.Message != "" {
			t.Fatal(Err.Message)
		}
		if Err := SaveTofaItems(ctx, step.server, step.items); Err.Message != "" {
			t.Fatal(Err.Message)
		}
	}
	// Saving again replaces it
	dune.Edition = "Director's Cut"
	if Err := SaveTofaItems(ctx, "tofa-1", []TofaItem{dune}); Err.Message != "" {
		t.Fatal(Err.Message)
	}
	revision, items, Err := GetTofaItems(ctx, "tofa-1")
	if Err.Message != "" || revision != 10 || len(items) != 2 {
		t.Fatalf("saved = %d %+v %s", revision, items, Err.Message)
	}
	for _, item := range items {
		if item.MediaID == "m1" && item != dune {
			t.Errorf("Dune = %+v, want %+v", item, dune)
		}
		if item.MediaID == "s1" && item != show {
			t.Errorf("show = %+v, want %+v", item, show)
		}
	}

	// A changed item is removed, only on its own server
	if Err := SyncTofaItems(ctx, "tofa-1", 11, []string{"m1", "gone"}, false); Err.Message != "" {
		t.Fatal(Err.Message)
	}
	if revision, items, _ := GetTofaItems(ctx, "tofa-1"); revision != 11 || len(items) != 1 || items[0].MediaID != "s1" {
		t.Errorf("after the change = %d %+v", revision, items)
	}
	if revision, items, _ := GetTofaItems(ctx, "tofa-2"); revision != 10 || len(items) != 1 {
		t.Errorf("other server = %d %+v", revision, items)
	}

	// A full sync removes everything
	if Err := SyncTofaItems(ctx, "tofa-1", 50, nil, true); Err.Message != "" {
		t.Fatal(Err.Message)
	}
	if revision, items, _ := GetTofaItems(ctx, "tofa-1"); revision != 50 || len(items) != 0 {
		t.Errorf("after a full sync = %d %+v", revision, items)
	}
}
