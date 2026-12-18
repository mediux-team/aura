package database

import (
	"aura/models"
	"slices"
	"testing"
)

func TestFutureTypesRequireMatchingSeasonsAndEpisodes(t *testing.T) {
	db := openTestMediaDB(t)
	ctx := testContext()
	show := models.MediaItem{TMDB_ID: "1", LibraryTitle: "TV", RatingKey: "show", Type: "show", Title: "Show",
		Series: &models.MediaItemSeries{Seasons: []models.MediaItemSeason{
			{SeasonNumber: 1, Episodes: []models.MediaItemEpisode{{SeasonNumber: 1, EpisodeNumber: 1}}},
		}}}
	types := models.SelectedTypes{SeasonPoster: true, SeasonBackdrop: true, Titlecard: true}
	set := func(id string) models.DBPosterSetDetail {
		return models.DBPosterSetDetail{SelectedTypes: types, PosterSet: models.PosterSet{
			BaseSetInfo: models.BaseSetInfo{ID: id, Type: "show", Title: id, Creator: id},
			Images: []models.ImageFile{
				{ID: id + "-specials", Type: "season_poster", SeasonNumber: new(0)},
				{ID: id + "-backdrop", Type: "season_backdrop", SeasonNumber: new(2)},
				{ID: id + "-card", Type: "titlecard", SeasonNumber: new(1), EpisodeNumber: new(2)},
			},
		}}
	}
	save := func(sets ...models.DBPosterSetDetail) {
		t.Helper()
		if err := db.UpsertSavedItem(ctx, models.DBSavedItem{MediaItem: show, PosterSets: sets}); err.Message != "" {
			t.Fatal(err.Message)
		}
	}
	check := func(wantCount int, wantImages models.SelectedTypes) {
		t.Helper()
		_, _, sets, err := db.CheckIfMediaItemExists(ctx, show.TMDB_ID, show.LibraryTitle, "")
		if err.Message != "" {
			t.Fatal(err.Message)
		}
		states, err := db.GetLibraryDBStates(ctx, show.LibraryTitle)
		if err.Message != "" {
			t.Fatal(err.Message)
		}
		for _, got := range [][]models.DBSavedSet{sets, states[dbStateKey(show.TMDB_ID, "")].Sets} {
			if len(got) != wantCount {
				t.Fatalf("got %v, want %d sets", got, wantCount)
			}
			for _, s := range got {
				if s.SelectedTypes != types || models.SelectedTypesFrom(s.ImageTypes) != wantImages {
					t.Errorf("set %s selected %v, images %v, want %v and %v", s.ID, s.SelectedTypes, s.ImageTypes, types, wantImages)
				}
			}
		}
	}
	save(set("a"))
	save(set("b"))
	check(2, models.SelectedTypes{})
	save(set("b"), set("a"))
	check(2, models.SelectedTypes{})
	show.Series.Seasons[0].Episodes = append(show.Series.Seasons[0].Episodes, models.MediaItemEpisode{SeasonNumber: 1, EpisodeNumber: 2})
	show.Series.Seasons = append(show.Series.Seasons, models.MediaItemSeason{SeasonNumber: 0}, models.MediaItemSeason{SeasonNumber: 2})
	save(set("a"))
	check(1, types)
}

func TestFutureTypesWaitOnSeveralSets(t *testing.T) {
	db := openTestMediaDB(t)
	ctx := testContext()
	movie := models.MediaItem{TMDB_ID: "1", LibraryTitle: "Movies", RatingKey: "1", Type: "movie", Title: "Movie", Year: 2020,
		Movie: &models.MediaItemMovie{File: models.MediaItemFile{Path: "/movies/Movie.mkv"}}}
	set := func(id string, types models.SelectedTypes, imageTypes ...string) models.DBPosterSetDetail {
		images := []models.ImageFile{}
		for _, imageType := range imageTypes {
			images = append(images, models.ImageFile{ID: id + "-" + imageType, Type: imageType, ItemTMDB_ID: "1"})
		}
		return models.DBPosterSetDetail{
			PosterSet:     models.PosterSet{BaseSetInfo: models.BaseSetInfo{ID: id, Type: "movie", Title: id, Creator: "creator"}, Images: images},
			SelectedTypes: types,
		}
	}
	save := func(sets ...models.DBPosterSetDetail) {
		t.Helper()
		if Err := db.UpsertSavedItem(ctx, models.DBSavedItem{MediaItem: movie, PosterSets: sets}); Err.Message != "" {
			t.Fatal(Err.Message)
		}
	}
	want := func(step string, wantTypes map[string][]string) {
		t.Helper()
		_, _, sets, Err := db.CheckIfMediaItemExists(ctx, "1", "Movies", "")
		if Err.Message != "" {
			t.Fatal(Err.Message)
		}
		got := map[string][]string{}
		for _, saved := range sets {
			got[saved.ID] = saved.SelectedTypes.Names()
		}
		for id, names := range wantTypes {
			if !slices.Equal(got[id], names) {
				t.Errorf("%s: set %s has %v, want %v", step, id, got[id], names)
			}
		}
		if len(got) != len(wantTypes) {
			t.Errorf("%s: saved sets %v, want %v", step, got, wantTypes)
		}
	}
	posterLogo := models.SelectedTypes{Poster: true, Logo: true}
	backdropLogo := models.SelectedTypes{Backdrop: true, Logo: true}

	// Neither set has a logo yet, so both wait on it
	save(set("a", posterLogo, "poster"))
	save(set("b", backdropLogo, "backdrop"))
	want("both waiting", map[string][]string{"a": {"poster", "logo"}, "b": {"backdrop", "logo"}})

	// A new poster for A doesn't take the logo from B
	save(set("a", posterLogo, "poster"))
	want("other image", map[string][]string{"a": {"poster", "logo"}, "b": {"backdrop", "logo"}})

	// Saving every set, like Edit does, keeps both waiting
	save(set("a", posterLogo, "poster"), set("b", backdropLogo, "backdrop"))
	want("edit", map[string][]string{"a": {"poster", "logo"}, "b": {"backdrop", "logo"}})

	// B gets a logo first and keeps it
	save(set("b", backdropLogo, "backdrop", "logo"))
	want("b got one", map[string][]string{"a": {"poster"}, "b": {"backdrop", "logo"}})
	_, _, sets, _ := db.CheckIfMediaItemExists(ctx, "1", "Movies", "")
	for _, saved := range sets {
		if saved.ID == "b" && !slices.Contains(saved.ImageTypes, "logo") {
			t.Errorf("set b image types = %v, want the logo", saved.ImageTypes)
		}
	}

	// A set that picks the logo without having one still takes it from the set that has one
	save(set("c", models.SelectedTypes{Logo: true}))
	want("taken", map[string][]string{"a": {"poster"}, "b": {"backdrop"}, "c": {"logo"}})

	// A set that loses its last type is removed, as before
	save(set("d", models.SelectedTypes{Logo: true}, "logo"))
	want("last type", map[string][]string{"a": {"poster"}, "b": {"backdrop"}, "d": {"logo"}})
}
