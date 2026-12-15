package mediaserver

import (
	"aura/cache"
	"aura/database"
	"aura/logging"
	"aura/models"
	"context"
	"testing"
	"time"
)

func TestMissingLongEnough(t *testing.T) {
	previous := cache.LibraryStore
	t.Cleanup(func() { cache.LibraryStore = previous })
	cache.LibraryStore = cache.Cache_NewLibraryCache()
	cache.LibraryStore.UpdateSection(&models.LibrarySection{LibrarySectionBase: models.LibrarySectionBase{Title: "Movies"}, MediaItems: []models.MediaItem{{TMDB_ID: "9", LibraryTitle: "Movies", RatingKey: "k9"}}})

	now := time.Unix(100*86400, 0)
	daysAgo := func(days int) int64 { return now.Add(-time.Duration(days) * 24 * time.Hour).Unix() }
	gone := func(lastSeen int64) database.MediaItemWithFlags {
		return database.MediaItemWithFlags{TMDB_ID: "1", LibraryTitle: "Movies", HasSavedSet: true, LastSeenAt: lastSeen}
	}
	onServer := gone(daysAgo(40))
	onServer.OnServer = true
	otherLibrary := gone(daysAgo(40))
	otherLibrary.LibraryTitle = "Shows"

	tests := []struct {
		name string
		item database.MediaItemWithFlags
		days int
		want bool
	}{
		{"missing longer than the setting", gone(daysAgo(31)), 30, true},
		{"missing exactly the setting", gone(daysAgo(30)), 30, true},
		{"missing for less", gone(daysAgo(29)), 30, false},
		{"a full day", gone(now.Add(-24 * time.Hour).Unix()), 1, true},
		{"less than a full day", gone(now.Add(-23 * time.Hour).Unix()), 1, false},
		{"setting off", gone(daysAgo(400)), 0, false},
		{"not marked gone by a library load yet", onServer, 30, false},
		{"never seen by a library load", gone(0), 30, false},
		{"its library isn't loaded", otherLibrary, 30, false},
	}
	for _, tc := range tests {
		if got := missingLongEnough(tc.item, tc.days, now); got != tc.want {
			t.Errorf("%s = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestRemoveMissingItem(t *testing.T) {
	previousSets, previousItem := removeSavedSets, removeItem
	t.Cleanup(func() { removeSavedSets, removeItem = previousSets, previousItem })
	var calls []string
	removeSavedSets = func(ctx context.Context, tmdbID, libraryTitle, edition string) logging.LogErrorInfo {
		calls = append(calls, "sets "+tmdbID+"|"+libraryTitle+"|"+edition)
		return logging.LogErrorInfo{}
	}
	removeItem = func(ctx context.Context, tmdbID, libraryTitle, edition string) logging.LogErrorInfo {
		calls = append(calls, "item "+tmdbID+"|"+libraryTitle+"|"+edition)
		return logging.LogErrorInfo{}
	}

	// The saved sets first, so their images go with them, then the item
	item := database.MediaItemWithFlags{TMDB_ID: "1", LibraryTitle: "Movies", Edition: "Extended"}
	if Err := removeMissingItem(context.Background(), item); Err.Message != "" {
		t.Fatal(Err.Message)
	}
	if len(calls) != 2 || calls[0] != "sets 1|Movies|Extended" || calls[1] != "item 1|Movies|Extended" {
		t.Errorf("calls = %v", calls)
	}

	// The item stays when its saved sets can't be removed
	calls = nil
	removeSavedSets = func(ctx context.Context, tmdbID, libraryTitle, edition string) logging.LogErrorInfo {
		return logging.LogErrorInfo{Message: "locked"}
	}
	if Err := removeMissingItem(context.Background(), item); Err.Message != "locked" || len(calls) != 0 {
		t.Errorf("failed removal = %q, calls %v", Err.Message, calls)
	}
}
