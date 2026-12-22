package savedsets

import (
	"aura/logging"
	"aura/models"
	"context"
	"slices"
	"testing"
)

// setupItemsBulk has a library with saved item 1, plain items 2 and 3, 4 always ignored and 5 ignored until a set
func setupItemsBulk(t *testing.T) *[]string {
	calls := setupBulk(t)
	previousFind, previousIgnore, previousStop := findLibraryItem, ignoreItem, stopIgnoringItem
	previousUntil, previousIndex := ignoreUntilNewSets, refreshTitleIndex
	t.Cleanup(func() {
		findLibraryItem, ignoreItem, stopIgnoringItem = previousFind, previousIgnore, previousStop
		ignoreUntilNewSets, refreshTitleIndex = previousUntil, previousIndex
	})
	library := map[string]models.MediaItem{
		"1": {TMDB_ID: "1", DBSavedSets: []models.DBSavedSet{{ID: "set-1"}}},
		"2": {TMDB_ID: "2"},
		"3": {TMDB_ID: "3"},
		"4": {TMDB_ID: "4", IgnoredInDB: true, IgnoredMode: "always"},
		"5": {TMDB_ID: "5", IgnoredInDB: true, IgnoredMode: "until-set-available"},
	}
	findLibraryItem = func(_, tmdbID, _ string) (*models.MediaItem, bool) {
		item, found := library[tmdbID]
		return &item, found
	}
	ignoreItem = func(_ context.Context, tmdbID, _, _, mode, _ string) logging.LogErrorInfo {
		*calls = append(*calls, "ignore "+tmdbID+" "+mode)
		return logging.LogErrorInfo{}
	}
	stopIgnoringItem = func(_ context.Context, tmdbID, _, _ string) logging.LogErrorInfo {
		*calls = append(*calls, "unignore "+tmdbID)
		return logging.LogErrorInfo{}
	}
	ignoreUntilNewSets = func(_ context.Context, item models.MediaItem) (string, logging.LogErrorInfo) {
		if item.TMDB_ID == "3" {
			return "", logging.LogErrorInfo{Message: "MediUX is down"}
		}
		*calls = append(*calls, "until "+item.TMDB_ID)
		return "until-set-available", logging.LogErrorInfo{}
	}
	refreshTitleIndex = func(context.Context) logging.LogErrorInfo { return logging.LogErrorInfo{} }
	return calls
}

func TestItemsBulk(t *testing.T) {
	calls := setupItemsBulk(t)
	items := []Item{}
	for _, id := range []string{"1", "2", "3", "4", "5", "9"} { // 9 isn't in the library anymore
		items = append(items, Item{TMDB_ID: id, LibraryTitle: "Movies"})
	}
	for _, tc := range []struct {
		action                string
		want                  []string
		done, skipped, failed int
	}{
		{ItemsIgnoreAlways, []string{"ignore 2 always", "ignore 3 always", "ignore 4 always", "ignore 5 always"}, 4, 1, 1},
		{ItemsIgnoreUntilNewSet, []string{"until 2", "until 4"}, 3, 1, 2},
		{ItemsStopIgnoring, []string{"unignore 4", "unignore 5"}, 5, 0, 1},
		{ActionNotifyOn, []string{"watch 1"}, 1, 4, 1},
		{ActionNotifyOff, []string{"stop 1", "stop 2", "stop 3", "stop 4", "stop 5"}, 5, 0, 1},
	} {
		*calls = nil
		started, err := StartItemsBulk(tc.action, items)
		if err != nil {
			t.Fatal(err)
		}
		task := waitForTask(t, started.ID)
		result, _ := task.Result.(ItemsBulkResult)
		if !slices.Equal(*calls, tc.want) {
			t.Errorf("%s calls = %v, want %v", tc.action, *calls, tc.want)
		}
		if result.Done != tc.done || result.Skipped != tc.skipped || task.Failed != tc.failed || task.Done != len(items) {
			t.Errorf("%s = %+v, %d failed, %d of %d, want %d done, %d skipped, %d failed", tc.action, result, task.Failed, task.Done, len(items), tc.done, tc.skipped, tc.failed)
		}
	}
	if _, err := StartItemsBulk("delete", items); err == nil {
		t.Error("delete should be refused")
	}
	if _, err := StartItemsBulk(ItemsIgnoreAlways, nil); err == nil {
		t.Error("no items should be refused")
	}
}

// Cancelling stops after the item being done, and a second action has to wait
func TestCancelItemsBulk(t *testing.T) {
	calls := setupItemsBulk(t)
	reached, release := make(chan struct{}), make(chan struct{})
	ignoreItem = func(_ context.Context, tmdbID, _, _, _, _ string) logging.LogErrorInfo {
		*calls = append(*calls, tmdbID)
		close(reached)
		<-release
		return logging.LogErrorInfo{}
	}
	items := []Item{{TMDB_ID: "2", LibraryTitle: "Movies"}, {TMDB_ID: "3", LibraryTitle: "Movies"}}
	started, err := StartItemsBulk(ItemsIgnoreAlways, items)
	if err != nil {
		t.Fatal(err)
	}
	<-reached
	if _, err := StartItemsBulk(ItemsStopIgnoring, items); err == nil {
		t.Error("a second action should wait")
	}
	if _, cancelled := CancelItemsBulk(); !cancelled {
		t.Error("the action wasn't cancelled")
	}
	close(release)
	task := waitForTask(t, started.ID)
	if !task.Cancelled || !slices.Equal(*calls, []string{"2"}) {
		t.Errorf("cancelled = %v, calls = %v, want only item 2", task.Cancelled, *calls)
	}
	if _, cancelled := CancelItemsBulk(); cancelled {
		t.Error("nothing was running to cancel")
	}
}
