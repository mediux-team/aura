package home

import (
	"aura/config"
	"aura/logging"
	"aura/mediux"
	"aura/models"
	"context"
	"strings"
	"testing"
	"time"
)

// Only creators you've never used, ranked or followed are new to you
func TestNewSetsNewToYou(t *testing.T) {
	testLibrary(t)
	testCovers(t)
	t.Cleanup(func() { coverCache.covers = nil })
	previousPrefs := config.Current.UserPreferences
	previousUsed, previousFollowed := getUsedCreators, getFollowedAndHidden
	t.Cleanup(func() {
		config.Current.UserPreferences = previousPrefs
		getUsedCreators, getFollowedAndHidden = previousUsed, previousFollowed
	})
	config.Current.UserPreferences.FavoriteCreators = []string{"Favorite"}
	config.Current.UserPreferences.FavoriteCreatorsByType = map[string][]string{"logo": {"LogoFavorite"}}
	usedErr := logging.LogErrorInfo{}
	getUsedCreators = func(context.Context) (map[string]bool, logging.LogErrorInfo) {
		return map[string]bool{"used": true}, usedErr
	}
	followedErr := logging.LogErrorInfo{}
	getFollowedAndHidden = func(context.Context) ([]models.MediuxCreatorInfo, logging.LogErrorInfo) {
		return []models.MediuxCreatorInfo{{Username: "Followed", Follow: true}}, followedErr
	}

	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	feed := []mediux.ChangedSet{}
	add := func(id, creator, tmdbID string, hoursAgo int) {
		feed = append(feed, mediux.ChangedSet{ID: id, Type: "movie", ItemTMDB_ID: tmdbID, Creator: creator, UpdatedAt: now.Add(-time.Duration(hoursAgo) * time.Hour)})
	}
	add("used", "Used", "603", 1)
	add("favorite", "favorite", "603", 1)
	add("logo", "logofavorite", "603", 1)
	add("followed", "followed", "603", 1)
	add("hidden", "HiddenOne", "603", 1)
	add("busy-old", "Busy", "603", 5)
	add("busy-new", "busy", "604", 2)
	add("fresh", "Fresh", "603", 3)
	add("missing", "Elsewhere", "999", 4)
	testFeed(t, now, feed)
	feedCache.hidden = map[string]bool{"hiddenone": true}

	ids := func(query NewSetsQuery) string {
		query.NewestFirst, query.NewToYou = true, true
		result := newSets(context.Background(), now, query)
		got := []string{}
		for _, set := range result.Sets {
			got = append(got, set.SetID)
		}
		return strings.Join(got, ",") + "|" + result.Error
	}
	if got := ids(NewSetsQuery{}); got != "busy-new,fresh,busy-old|" {
		t.Errorf("your items = %s", got)
	}
	if got := ids(NewSetsQuery{All: true}); got != "busy-new,fresh,missing,busy-old|" {
		t.Errorf("everything = %s", got)
	}
	// Each creator's newest set, counted that way too
	if got := ids(NewSetsQuery{OnePerCreator: true}); got != "busy-new,fresh|" {
		t.Errorf("one per creator = %s", got)
	}
	if total := newSets(context.Background(), now, NewSetsQuery{NewToYou: true, OnePerCreator: true, PerPage: 1}).Total; total != 2 {
		t.Errorf("one per creator total = %d, want 2", total)
	}

	// Without the followed creators the rest still count, without the used ones nothing is called new
	followedErr = logging.LogErrorInfo{Message: "MediUX returned 500"}
	if got := ids(NewSetsQuery{OnePerCreator: true}); got != "followed,busy-new,fresh|" {
		t.Errorf("without followed creators = %s", got)
	}
	usedErr = logging.LogErrorInfo{Message: "database is locked"}
	if got := ids(NewSetsQuery{}); got != "|database is locked" {
		t.Errorf("without used creators = %s", got)
	}
}
