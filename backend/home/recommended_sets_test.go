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
	t.Cleanup(func() {
		listRecommendedSets, allSavedSets, config.Current.UserPreferences, config.Current.MediaServer.Type = previousList, previousSaved, previousPrefs, previousServer
	})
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
		{ItemKey: matrix, SetID: "old", Creator: "a", Fills: []string{"logo"}, SetUpdatedAt: day(1)},
		{ItemKey: matrix, SetID: "new", Creator: "b", Fills: []string{"logo"}, SetUpdatedAt: day(5)},
		{ItemKey: matrix, SetID: "both", Creator: "c", Fills: []string{"logo", "square_art"}, SetUpdatedAt: day(2)},
		{ItemKey: matrix, SetID: "favorite", Creator: "Fav", Fills: []string{"logo"}, SetUpdatedAt: day(1)},
		// Saved since the check
		{ItemKey: matrix, SetID: "nowSaved", Creator: "d", Fills: []string{"logo"}},
		// Its thumb was filled since the check
		{ItemKey: matrix, SetID: "thumbOnly", Creator: "e", Fills: []string{"thumb"}},
		{ItemKey: matrix4K, SetID: "4k", Creator: "f", Fills: []string{"logo"}, SetUpdatedAt: day(3)},
		{ItemKey: breakingBad, SetID: "titlecards", SetType: "show", Creator: "g", Fills: []string{"titlecard", "logo"}, SetUpdatedAt: day(4)},
		// Not on the media server anymore
		{ItemKey: gone, SetID: "gone", Creator: "h", Fills: []string{"logo"}},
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

	// Pages
	ids, result = get(RecommendedSetsQuery{Page: 2, PerPage: 4})
	if !slices.Equal(ids, want[4:]) || result.Total != len(want) || result.Page != 2 || result.PerPage != 4 {
		t.Errorf("page 2 = %v (total %d)", ids, result.Total)
	}
	if ids, _ := get(RecommendedSetsQuery{Page: 9, PerPage: 4}); len(ids) != 0 {
		t.Errorf("past the last page = %v", ids)
	}

	// With a logo in the Download Defaults, the show's logo is missing too though no saved set selects it
	config.Current.UserPreferences.DownloadDefaults = []string{"logo"}
	_, result = get(RecommendedSetsQuery{SetType: "show"})
	if len(result.Sets) != 1 || !slices.Equal(result.Sets[0].Fills, []string{"titlecard", "logo"}) {
		t.Errorf("show sets with a logo default = %+v, want titlecards and a logo", result.Sets)
	}
}
