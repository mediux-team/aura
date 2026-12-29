package home

import (
	"aura/config"
	"aura/database"
	"aura/logging"
	"aura/models"
	"context"
	"slices"
	"testing"
	"time"
)

func TestGetRecommendedSets(t *testing.T) {
	testLibrary(t)
	previousList, previousSaved, previousPrefs, previousServer := listRecommendedSets, allSavedSets, config.Current.UserPreferences, config.Current.MediaServer.Type
	previousDismissals, previousWatched, previousDismiss, previousRestore := listDismissals, listWatchedItems, dismissRecommended, restoreRecommended
	previousCreators := getFollowedAndHidden
	t.Cleanup(func() {
		listRecommendedSets, allSavedSets, config.Current.UserPreferences, config.Current.MediaServer.Type = previousList, previousSaved, previousPrefs, previousServer
		listDismissals, listWatchedItems, dismissRecommended, restoreRecommended = previousDismissals, previousWatched, previousDismiss, previousRestore
		getFollowedAndHidden = previousCreators
	})
	// Hidden on MediUX after the check found its set
	getFollowedAndHidden = func(context.Context) ([]models.MediuxCreatorInfo, logging.LogErrorInfo) {
		return []models.MediuxCreatorInfo{{Username: "hidden", Hide: true}, {Username: "a", Follow: true}}, logging.LogErrorInfo{}
	}
	// The dismissals, kept like the table: by item and set, an empty set for the whole item
	dismissed := map[database.ItemKey]map[string]database.RecommendationDismissal{}
	listDismissals = func(context.Context) ([]database.RecommendationDismissal, logging.LogErrorInfo) {
		list := []database.RecommendationDismissal{}
		for _, sets := range dismissed {
			for _, dismissal := range sets {
				list = append(list, dismissal)
			}
		}
		return list, logging.LogErrorInfo{}
	}
	dismissRecommended = func(_ context.Context, dismissal database.RecommendationDismissal) logging.LogErrorInfo {
		if dismissed[dismissal.ItemKey] == nil {
			dismissed[dismissal.ItemKey] = map[string]database.RecommendationDismissal{}
		}
		dismissed[dismissal.ItemKey][dismissal.SetID] = dismissal
		return logging.LogErrorInfo{}
	}
	restoreRecommended = func(_ context.Context, item database.ItemKey, setID string) logging.LogErrorInfo {
		delete(dismissed[item], setID)
		return logging.LogErrorInfo{}
	}
	listWatchedItems = func(context.Context) ([]database.WatchedItem, logging.LogErrorInfo) {
		return []database.WatchedItem{{TMDB_ID: "1396", LibraryTitle: "Series"}}, logging.LogErrorInfo{}
	}
	config.Current.UserPreferences.FavoriteCreators = []string{"fav"}
	config.Current.UserPreferences.DownloadDefaults = nil
	config.Current.UserPreferences.LibraryDownloadDefaults = nil
	config.Current.MediaServer.Type = "Plex"

	matrix := database.ItemKey{TMDB_ID: "603", LibraryTitle: "Movies"}
	matrix4K := database.ItemKey{TMDB_ID: "603", LibraryTitle: "Movies 4K"}
	breakingBad := database.ItemKey{TMDB_ID: "1396", LibraryTitle: "Series"}
	gone := database.ItemKey{TMDB_ID: "999", LibraryTitle: "Movies"}
	day := func(d int) time.Time { return time.Date(2026, 12, d, 0, 0, 0, 0, time.UTC) }
	kept := []database.RecommendedSet{
		// Found before fill images were kept
		{ItemKey: matrix, SetID: "old", Creator: "a", Fills: []string{"logo"}, SetUpdatedAt: day(1), Image: &models.ImageFile{ID: "old-cover"}},
		{ItemKey: matrix, SetID: "new", Creator: "b", Fills: []string{"logo"}, SetUpdatedAt: day(5)},
		{ItemKey: matrix, SetID: "both", Creator: "c", Fills: []string{"logo", "square_art"}, SetUpdatedAt: day(2),
			Image: &models.ImageFile{ID: "both-poster"}, FillImages: map[string]models.ImageFile{"logo": {ID: "both-logo"}, "square_art": {ID: "both-square"}}},
		{ItemKey: matrix, SetID: "favorite", Creator: "Fav", Fills: []string{"logo"}, SetUpdatedAt: day(1)},
		// Saved since the check
		{ItemKey: matrix, SetID: "nowSaved", Creator: "d", Fills: []string{"logo"}},
		// Its thumb was filled since the check
		{ItemKey: matrix, SetID: "thumbOnly", Creator: "e", Fills: []string{"thumb"}},
		{ItemKey: matrix4K, SetID: "4k", Creator: "f", Fills: []string{"logo"}, SetUpdatedAt: day(3)},
		{ItemKey: breakingBad, SetID: "titlecards", SetType: "show", Creator: "g", Fills: []string{"logo", "titlecard"}, SetUpdatedAt: day(4),
			FillImages: map[string]models.ImageFile{"logo": {ID: "bb-logo"}, "titlecard": {ID: "bb-titlecard"}}},
		// Not on the media server anymore
		{ItemKey: gone, SetID: "gone", Creator: "h", Fills: []string{"logo"}},
		// Its creator is hidden now
		{ItemKey: matrix, SetID: "hidden", Creator: "Hidden", Fills: []string{"logo", "square_art"}, SetUpdatedAt: day(6)},
	}
	listRecommendedSets = func(context.Context) ([]database.RecommendedSet, logging.LogErrorInfo) {
		return kept, logging.LogErrorInfo{}
	}
	waiting := models.DBSavedSet{ID: "mine", SelectedTypes: models.SelectedTypes{Poster: true, Logo: true, SquareArt: true, Thumb: true}, ImageTypes: []string{"poster"}}
	saved := map[database.ItemKey][]models.DBSavedSet{
		matrix:      {waiting, {ID: "nowSaved", SelectedTypes: models.SelectedTypes{Thumb: true}, ImageTypes: []string{"thumb"}}},
		matrix4K:    {waiting},
		breakingBad: {{ID: "show", SelectedTypes: models.SelectedTypes{Poster: true, Titlecard: true}, ImageTypes: []string{"poster"}}},
		gone:        {waiting},
	}
	allSavedSets = func(context.Context) (map[database.ItemKey][]models.DBSavedSet, logging.LogErrorInfo) {
		return saved, logging.LogErrorInfo{}
	}

	get := func(query RecommendedSetsQuery) (ids []string, result RecommendedSets) {
		t.Helper()
		result, Err := GetRecommendedSets(context.Background(), query)
		if Err.Message != "" {
			t.Fatal(Err.Message)
		}
		for _, set := range result.Sets {
			ids = append(ids, set.Item.LibraryTitle+"|"+set.SetID)
		}
		return ids, result
	}

	// Favorites first, then the most types filled, then newest
	ids, result := get(RecommendedSetsQuery{})
	want := []string{"Movies|favorite", "Movies|both", "Movies|new", "Series|titlecards", "Movies 4K|4k", "Movies|old"}
	if !slices.Equal(ids, want) || result.Total != len(want) {
		t.Errorf("sets = %v (total %d), want %v", ids, result.Total, want)
	}
	// The show isn't waiting on a logo, only titlecards
	for _, set := range result.Sets {
		if set.SetID == "titlecards" && !slices.Equal(set.Fills, []string{"titlecard"}) {
			t.Errorf("titlecards fills = %v, want only titlecard", set.Fills)
		}
		if set.SetID == "favorite" && set.FavoriteRank != 1 {
			t.Errorf("favorite rank = %d", set.FavoriteRank)
		}
	}

	// Filters
	if ids, _ := get(RecommendedSetsQuery{ImageType: "square_art"}); !slices.Equal(ids, []string{"Movies|both"}) {
		t.Errorf("square art = %v", ids)
	}
	if ids, _ := get(RecommendedSetsQuery{Library: "Movies 4K"}); !slices.Equal(ids, []string{"Movies 4K|4k"}) {
		t.Errorf("Movies 4K = %v", ids)
	}
	if ids, result := get(RecommendedSetsQuery{Library: "Nope"}); len(ids) != 0 || result.Total != 0 {
		t.Errorf("unknown library = %v", ids)
	}

	if ids, _ := get(RecommendedSetsQuery{SetType: "show"}); !slices.Equal(ids, []string{"Series|titlecards"}) {
		t.Errorf("show sets = %v", ids)
	}
	if ids, _ := get(RecommendedSetsQuery{Favorites: true}); !slices.Equal(ids, []string{"Movies|favorite"}) {
		t.Errorf("favorite creators = %v", ids)
	}
	if ids, _ := get(RecommendedSetsQuery{Creator: " FA "}); !slices.Equal(ids, []string{"Movies|favorite"}) {
		t.Errorf("creator search = %v", ids)
	}

	if ids, _ := get(RecommendedSetsQuery{Search: "breaking"}); !slices.Equal(ids, []string{"Series|titlecards"}) {
		t.Errorf("title search = %v", ids)
	}

	// Pages
	ids, result = get(RecommendedSetsQuery{Page: 2, PerPage: 4})
	if !slices.Equal(ids, want[4:]) || result.Total != len(want) || result.Page != 2 || result.PerPage != 4 {
		t.Errorf("page 2 = %v (total %d)", ids, result.Total)
	}
	if ids, _ := get(RecommendedSetsQuery{Page: 9, PerPage: 4}); len(ids) != 0 {
		t.Errorf("past the last page = %v", ids)
	}

	// By item title, each item's sets together in the usual order. Both The Matrix items stay apart, by library.
	if ids, _ := get(RecommendedSetsQuery{Sort: SortByTitle}); !slices.Equal(ids, []string{
		"Series|titlecards", "Movies|favorite", "Movies|both", "Movies|new", "Movies|old", "Movies 4K|4k",
	}) {
		t.Errorf("by title = %v", ids)
	}

	// The image is of a missing type: the first, or the filtered one. Sets found before keep their cover.
	images := func(query RecommendedSetsQuery) map[string]string {
		_, result := get(query)
		ids := map[string]string{}
		for _, set := range result.Sets {
			if set.Image != nil {
				ids[set.SetID] = set.Image.ID
			}
		}
		return ids
	}
	shown := images(RecommendedSetsQuery{})
	// The show isn't missing a logo, so its titlecard
	if shown["both"] != "both-logo" || shown["titlecards"] != "bb-titlecard" || shown["old"] != "old-cover" {
		t.Errorf("images = %v", shown)
	}
	if shown := images(RecommendedSetsQuery{ImageType: "square_art"}); shown["both"] != "both-square" {
		t.Errorf("images with the square art filter = %v", shown)
	}

	// Only items with Notify on New Sets on
	if ids, _ := get(RecommendedSetsQuery{Watched: true}); !slices.Equal(ids, []string{"Series|titlecards"}) {
		t.Errorf("watched = %v", ids)
	}

	// Dismissing: a set, a set until it's updated, and every set of an item
	dismiss := func(item database.ItemKey, setID, how string) {
		t.Helper()
		if Err := DismissRecommendedSet(context.Background(), item, setID, how); Err.Message != "" {
			t.Fatal(Err.Message)
		}
	}
	dismiss(matrix, "old", DismissSet)
	dismiss(matrix, "new", DismissUntilUpdated)
	dismiss(matrix4K, "4k", DismissItem)
	if ids, _ := get(RecommendedSetsQuery{}); !slices.Equal(ids, []string{"Movies|favorite", "Movies|both", "Series|titlecards"}) {
		t.Errorf("after dismissing = %v", ids)
	}
	_, result = get(RecommendedSetsQuery{Dismissed: true})
	how := map[string]string{}
	for _, set := range result.Sets {
		how[set.SetID] = set.Dismissed
	}
	if len(how) != 3 || how["old"] != DismissSet || how["new"] != DismissUntilUpdated || how["4k"] != DismissItem {
		t.Errorf("dismissed = %v", how)
	}
	// The whole item stays dismissed for sets found later
	kept = append(kept, database.RecommendedSet{ItemKey: matrix4K, SetID: "later", Creator: "i", Fills: []string{"logo"}})
	if ids, _ := get(RecommendedSetsQuery{Library: "Movies 4K"}); len(ids) != 0 {
		t.Errorf("Movies 4K after dismissing the item = %v", ids)
	}
	// Resuming the item brings back the other sets, keeping both individual dismissals.
	dismiss(matrix, "both", DismissItem)
	if ids, _ := get(RecommendedSetsQuery{Library: "Movies"}); len(ids) != 0 {
		t.Errorf("sets while the item is dismissed = %v", ids)
	}
	if Err := RestoreRecommendedSet(context.Background(), matrix, "both", DismissItem); Err.Message != "" {
		t.Fatal(Err.Message)
	}
	if ids, _ := get(RecommendedSetsQuery{Library: "Movies"}); !slices.Equal(ids, []string{"Movies|favorite", "Movies|both"}) {
		t.Errorf("sets after resuming recommendations = %v, want only favorite and both", ids)
	}
	// A set dismissed until updated comes back once MediUX updates it
	kept[1].SetUpdatedAt = day(6)
	if ids, _ := get(RecommendedSetsQuery{}); !slices.Contains(ids, "Movies|new") {
		t.Errorf("updated set = %v, want it back", ids)
	}
	// Restoring
	for _, r := range []struct {
		item       database.ItemKey
		setID, how string
	}{{matrix, "old", DismissSet}, {matrix4K, "4k", DismissItem}} {
		if Err := RestoreRecommendedSet(context.Background(), r.item, r.setID, r.how); Err.Message != "" {
			t.Fatal(Err.Message)
		}
	}
	if ids, _ := get(RecommendedSetsQuery{Dismissed: true}); len(ids) != 0 {
		t.Errorf("dismissed after restoring = %v", ids)
	}
	if Err := DismissRecommendedSet(context.Background(), matrix, "", DismissSet); Err.Message == "" {
		t.Error("dismissing a set without its ID should fail")
	}
	if Err := DismissRecommendedSet(context.Background(), matrix, "old", "forever"); Err.Message == "" {
		t.Error("an unknown way to dismiss should fail")
	}
	clear(dismissed)

	// With a logo in the Download Defaults, the show's logo is missing too though no saved set selects it
	config.Current.UserPreferences.DownloadDefaults = []string{"logo"}
	_, result = get(RecommendedSetsQuery{SetType: "show"})
	if len(result.Sets) != 1 || !slices.Equal(result.Sets[0].Fills, []string{"logo", "titlecard"}) {
		t.Errorf("show sets with a logo default = %+v, want titlecards and a logo", result.Sets)
	}
}
