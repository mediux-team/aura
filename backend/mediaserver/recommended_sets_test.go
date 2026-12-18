package mediaserver

import (
	"aura/cache"
	"aura/config"
	"aura/database"
	"aura/logging"
	"aura/models"
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"testing"
)

func recommendTestContext() context.Context {
	ctx, ld := logging.CreateLoggingContext(context.Background(), "test")
	return logging.WithCurrentAction(ctx, ld.AddAction("test", logging.LevelInfo))
}

// mediuxSet is a set on MediUX with an image of each type, for the item
func mediuxSet(id, creator, setType, tmdbID string, types ...string) models.SetRef {
	set := models.SetRef{PosterSet: models.PosterSet{BaseSetInfo: models.BaseSetInfo{ID: id, Title: "Set " + id, Type: setType, Creator: creator}}}
	for _, imageType := range types {
		set.Images = append(set.Images, models.ImageFile{ID: id + "-" + imageType, Type: imageType, ItemTMDB_ID: tmdbID})
	}
	return set
}

func TestRecommendedSetsFor(t *testing.T) {
	show := models.MediaItem{TMDB_ID: "2", Type: "show", LibraryTitle: "Series"}
	// Set A has a poster and backdrop and waits on a logo and square art, set B has season posters and waits on titlecards
	saved := []models.DBSavedSet{
		{ID: "A", SelectedTypes: models.SelectedTypes{Poster: true, Backdrop: true, Logo: true, SquareArt: true}, ImageTypes: []string{"poster", "backdrop"}},
		{ID: "B", SelectedTypes: models.SelectedTypes{SeasonPoster: true, Titlecard: true}, ImageTypes: []string{"season_poster"}},
	}
	sets := []models.SetRef{
		mediuxSet("A", "alpha", "show", "2", "poster", "backdrop", "logo"), // Saved
		mediuxSet("C", "charlie", "show", "2", "poster", "logo"),
		mediuxSet("D", "delta", "show", "2", "poster", "backdrop"), // Nothing missing
		mediuxSet("E", "hidden", "show", "2", "logo"),
		mediuxSet("F", "foxtrot", "show", "2", "titlecard", "square_art", "thumb"),
	}
	got := RecommendedSetsFor(show, sets, saved, models.MissingTypes(saved), map[string]bool{"hidden": true})
	fills := map[string][]string{}
	for _, set := range got {
		fills[set.SetID] = set.Fills
	}
	want := map[string][]string{"C": {"logo"}, "F": {"square_art", "titlecard"}}
	if len(fills) != len(want) || !slices.Equal(fills["C"], want["C"]) || !slices.Equal(fills["F"], want["F"]) {
		t.Errorf("recommended = %v, want %v", fills, want)
	}
	// The cover is the set's poster
	if got[0].Image == nil || got[0].Image.ID != "C-poster" || got[0].Creator != "charlie" || got[0].SetType != "show" {
		t.Errorf("set C = %+v", got[0])
	}

	// A collection set counts only with images of the movie itself
	movie := models.MediaItem{TMDB_ID: "100", Type: "movie", LibraryTitle: "Movies"}
	movieSaved := []models.DBSavedSet{{ID: "M", SelectedTypes: models.SelectedTypes{Poster: true, Logo: true}, ImageTypes: []string{"poster"}}}
	collectionSets := []models.SetRef{
		mediuxSet("X", "xray", "collection", "101", "poster", "logo"),
		mediuxSet("Y", "yankee", "collection", "100", "logo"),
	}
	got = RecommendedSetsFor(movie, collectionSets, movieSaved, models.MissingTypes(movieSaved), nil)
	if len(got) != 1 || got[0].SetID != "Y" || got[0].SetType != "collection" || got[0].Image == nil || got[0].Image.ID != "Y-logo" {
		t.Errorf("collection sets recommended = %+v, want only Y", got)
	}

	// Each filled type has an image: the first episode's titlecard, specials last, only the item's episodes
	episodes := func(numbers ...int) []models.MediaItemEpisode {
		list := []models.MediaItemEpisode{}
		for _, number := range numbers {
			list = append(list, models.MediaItemEpisode{EpisodeNumber: number})
		}
		return list
	}
	withSeasons := show
	withSeasons.Series = &models.MediaItemSeries{Seasons: []models.MediaItemSeason{
		{SeasonNumber: 0, Episodes: episodes(1)},
		{SeasonNumber: 1, Episodes: episodes(1, 2)},
	}}
	titlecard := func(season, episode int) models.ImageFile {
		return models.ImageFile{ID: fmt.Sprintf("G-S%dE%d", season, episode), Type: "titlecard", ItemTMDB_ID: "2", SeasonNumber: &season, EpisodeNumber: &episode}
	}
	cards := mediuxSet("G", "golf", "show", "2", "poster", "logo")
	cards.Images = append(cards.Images, titlecard(3, 1), titlecard(1, 2), titlecard(0, 1), titlecard(1, 1))
	got = RecommendedSetsFor(withSeasons, []models.SetRef{cards}, saved, models.MissingTypes(saved), nil)
	if len(got) != 1 || !slices.Equal(got[0].Fills, []string{"logo", "titlecard"}) {
		t.Fatalf("set G recommended = %+v", got)
	}
	if images := got[0].FillImages; len(images) != 2 || images["logo"].ID != "G-logo" || images["titlecard"].ID != "G-S1E1" {
		t.Errorf("set G fill images = %+v, want G-logo and G-S1E1", images)
	}
	if got[0].Image == nil || got[0].Image.ID != "G-poster" {
		t.Errorf("set G cover = %+v, want its poster", got[0].Image)
	}

	// Nothing missing, nothing recommended
	full := []models.DBSavedSet{{ID: "A", SelectedTypes: models.SelectedTypes{Poster: true}, ImageTypes: []string{"poster"}}}
	if got := RecommendedSetsFor(show, sets, full, models.MissingTypes(full), nil); len(got) != 0 {
		t.Errorf("recommended with nothing missing = %+v", got)
	}
}

// The job's check saves the recommended sets, clears them once nothing is missing, and can check only some items
func TestCheckRecommendedSets(t *testing.T) {
	t.Setenv(config.DatabasePathEnv, filepath.Join(t.TempDir(), "recommended.db"))
	previousDB, previousSets, previousHidden, previousItem := database.Client, getItemSets, getHiddenCreators, getItemFromLibrary
	previousStore, previousPrefs, previousServer := cache.LibraryStore, config.Current.UserPreferences, config.Current.MediaServer.Type
	t.Cleanup(func() {
		config.Current.UserPreferences, config.Current.MediaServer.Type = previousPrefs, previousServer
		database.Close(context.Background())
		database.Client = previousDB
		getItemSets, getHiddenCreators, getItemFromLibrary = previousSets, previousHidden, previousItem
		cache.LibraryStore = previousStore
	})
	cache.LibraryStore = cache.Cache_NewLibraryCache()
	// A logo is a Download Default, Silo takes no square art
	config.Current.UserPreferences.DownloadDefaults = []string{"poster", "logo", "square_art"}
	config.Current.UserPreferences.LibraryDownloadDefaults = nil
	config.Current.MediaServer.Type = "Silo"
	ctx := recommendTestContext()
	if _, Err := database.Init(ctx); Err.Message != "" {
		t.Fatal(Err.Message)
	}

	show := models.MediaItem{TMDB_ID: "2", LibraryTitle: "Series", RatingKey: "2", Type: "show", Title: "Show", Year: 2020}
	other := models.MediaItem{TMDB_ID: "3", LibraryTitle: "Series", RatingKey: "3", Type: "show", Title: "Other", Year: 2021}
	items := map[string]models.MediaItem{"2": show, "3": other}
	getItemFromLibrary = func(key database.ItemKey) (*models.MediaItem, bool) {
		item, ok := items[key.TMDB_ID]
		return &item, ok
	}
	getHiddenCreators = func(context.Context) map[string]bool { return map[string]bool{} }
	onMediux := map[string][]models.SetRef{
		"2": {mediuxSet("A", "alpha", "show", "2", "poster", "backdrop"), mediuxSet("C", "charlie", "show", "2", "logo")},
		"3": {mediuxSet("O", "oscar", "show", "3", "poster"), mediuxSet("P", "papa", "show", "3", "logo"), mediuxSet("Q", "quebec", "show", "3", "square_art")},
	}
	asked := []string{}
	getItemSets = func(_ context.Context, item models.MediaItem) ([]models.SetRef, logging.LogErrorInfo) {
		asked = append(asked, item.TMDB_ID)
		return onMediux[item.TMDB_ID], logging.LogErrorInfo{}
	}

	save := func(item models.MediaItem, setID string, has, waits models.SelectedTypes) {
		t.Helper()
		images := []models.ImageFile{}
		for _, imageType := range has.Names() {
			images = append(images, models.ImageFile{ID: setID + "-" + imageType, Type: imageType, ItemTMDB_ID: item.TMDB_ID})
		}
		// Saving a show needs its seasons, the library's copy has none
		item.Series = &models.MediaItemSeries{}
		saved := models.DBSavedItem{MediaItem: item, PosterSets: []models.DBPosterSetDetail{{
			PosterSet:     models.PosterSet{BaseSetInfo: models.BaseSetInfo{ID: setID, Type: "show", Title: setID, Creator: setID}, Images: images},
			SelectedTypes: has.Or(waits),
		}}}
		if Err := database.UpsertSavedItem(ctx, saved); Err.Message != "" {
			t.Fatal(Err.Message)
		}
	}
	recommended := func() []string {
		t.Helper()
		sets, Err := database.ListRecommendedSets(ctx)
		if Err.Message != "" {
			t.Fatal(Err.Message)
		}
		ids := []string{}
		for _, set := range sets {
			ids = append(ids, set.TMDB_ID+"|"+set.SetID)
		}
		slices.Sort(ids)
		return ids
	}

	// The show's set waits on a logo, the other show's set was saved before logos and doesn't select one
	save(show, "A", models.SelectedTypes{Poster: true, Backdrop: true}, models.SelectedTypes{Logo: true})
	save(other, "O", models.SelectedTypes{Poster: true}, models.SelectedTypes{})
	checked, found, Err := checkRecommendedSets(ctx, nil)
	if Err.Message != "" {
		t.Fatal(Err.Message)
	}
	if checked != 2 || found != 2 || !slices.Equal(recommended(), []string{"2|C", "3|P"}) {
		t.Errorf("first check = %d checked, %d found, %v", checked, found, recommended())
	}

	// Once the show's logo is saved, a check of only the show clears its sets and leaves the other's
	save(show, "C", models.SelectedTypes{Logo: true}, models.SelectedTypes{})
	asked = nil
	if checked, Err := CheckRecommendedSetsForItems(ctx, map[string]bool{"2": true}); Err.Message != "" || checked != 0 {
		t.Fatalf("checked = %d, %s", checked, Err.Message)
	}
	if len(asked) != 0 || !slices.Equal(recommended(), []string{"3|P"}) {
		t.Errorf("after the logo was saved: asked MediUX for %v, recommended %v", asked, recommended())
	}

	// Only Season 1 is in the library. The saved S02E01 card shouldn't hide a set with S01E01.
	show.Series = &models.MediaItemSeries{Seasons: []models.MediaItemSeason{
		{SeasonNumber: 1, Episodes: []models.MediaItemEpisode{{SeasonNumber: 1, EpisodeNumber: 1}}},
	}}
	cards := mediuxSet("D", "delta", "show", "2", "titlecard")
	cards.Images[0].SeasonNumber, cards.Images[0].EpisodeNumber = new(2), new(1)
	available := mediuxSet("E", "echo", "show", "2", "titlecard")
	available.Images[0].SeasonNumber, available.Images[0].EpisodeNumber = new(1), new(1)
	onMediux["2"] = []models.SetRef{cards, available}
	checkCards := func(want []string) {
		t.Helper()
		items["2"] = show
		if err := database.UpsertSavedItem(ctx, models.DBSavedItem{MediaItem: show, PosterSets: []models.DBPosterSetDetail{
			{PosterSet: cards.PosterSet, SelectedTypes: models.SelectedTypes{Titlecard: true}},
		}}); err.Message != "" {
			t.Fatal(err.Message)
		}
		if _, err := CheckRecommendedSetsForItems(ctx, map[string]bool{"2": true}); err.Message != "" {
			t.Fatal(err.Message)
		}
		if got := recommended(); !slices.Equal(got, want) {
			t.Errorf("recommended sets = %v, want %v", got, want)
		}
	}
	checkCards([]string{"2|E", "3|P"})
	show.Series.Seasons = append(show.Series.Seasons, models.MediaItemSeason{SeasonNumber: 2})
	checkCards([]string{"2|E", "3|P"})
	show.Series.Seasons[1].Episodes = []models.MediaItemEpisode{{SeasonNumber: 2, EpisodeNumber: 1}}
	checkCards([]string{"3|P"})
}
