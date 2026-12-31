package database

import (
	"aura/models"
	"slices"
	"testing"
	"time"
)

// New episodes are added, and the ones the show has stay as they were saved
func TestAddMediaItemEpisodes(t *testing.T) {
	db := openTestMediaDB(t)
	showID := seedMediaItem(t, db.conn, "2", "Series", "", "200", "show", 2)
	exec(t, db.conn, `INSERT INTO Series (id, media_item_id, season_count, episode_count, location) VALUES (5, ?, 1, 1, '/tv/Show');`, showID)
	exec(t, db.conn, `INSERT INTO Seasons (id, series_id, rating_key, season_number, episode_count) VALUES (6, 5, 's1', 1, 1);`)
	exec(t, db.conn, `INSERT INTO Episodes (season_id, rating_key, episode_number, title, path, size, duration) VALUES (6, 'e1', 1, 'One', '1.mp4', 1, 1);`)

	show := models.MediaItem{TMDB_ID: "2", LibraryTitle: "Series", Type: "show", Series: &models.MediaItemSeries{Seasons: []models.MediaItemSeason{
		{SeasonNumber: 1, RatingKey: "new", Episodes: []models.MediaItemEpisode{
			{EpisodeNumber: 1, RatingKey: "new", File: models.MediaItemFile{Path: "new.mkv"}},
			{EpisodeNumber: 2, RatingKey: "e2", Title: "Two", File: models.MediaItemFile{Path: "2.mkv", Size: 2, Duration: 3}}}},
		{SeasonNumber: 2, RatingKey: "s2", Episodes: []models.MediaItemEpisode{{EpisodeNumber: 1, RatingKey: "e3"}}},
	}}}
	if Err := db.AddMediaItemEpisodes(testContext(), show); Err.Message != "" {
		t.Fatal(Err.Message)
	}

	for name, query := range map[string]string{
		"the saved episode": `SELECT COUNT(*) FROM Episodes WHERE rating_key = 'e1' AND path = '1.mp4';`,
		"the saved season":  `SELECT COUNT(*) FROM Seasons WHERE rating_key = 's1' AND episode_count = 2;`,
		"the new episode":   `SELECT COUNT(*) FROM Episodes WHERE season_id = 6 AND episode_number = 2 AND rating_key = 'e2' AND title = 'Two' AND path = '2.mkv' AND size = 2 AND duration = 3;`,
		"the new season":    `SELECT COUNT(*) FROM Seasons sn JOIN Episodes ep ON ep.season_id = sn.id WHERE sn.season_number = 2 AND sn.rating_key = 's2' AND ep.rating_key = 'e3';`,
		"the show's counts": `SELECT COUNT(*) FROM Series WHERE season_count = 2 AND episode_count = 3 AND location = '/tv/Show';`,
		"no other episodes": `SELECT COUNT(*) = 3 FROM Episodes;`,
	} {
		if n := count(t, db.conn, query); n != 1 {
			t.Errorf("%s: rows = %d, want 1", name, n)
		}
	}

	if Err := db.AddMediaItemEpisodes(testContext(), models.MediaItem{TMDB_ID: "9", LibraryTitle: "Series", Series: &models.MediaItemSeries{}}); Err.Message == "" {
		t.Error("a show that isn't saved should be an error")
	}
}

func TestShowsWithoutEveryTitlecard(t *testing.T) {
	db := openTestMediaDB(t)
	previousClient := Client
	t.Cleanup(func() { Client = previousClient })
	Client = db
	ctx := testContext()

	card := func(setID string, season, episode int) models.ImageFile {
		return models.ImageFile{ID: setID + time.Duration(season*100+episode).String(), Type: "titlecard", SeasonNumber: &season, EpisodeNumber: &episode}
	}
	// Each show has S00E01, S01E01 and S02E01
	save := func(tmdbID, edition string, selected bool, seasons ...int) models.MediaItem {
		t.Helper()
		item := models.MediaItem{TMDB_ID: tmdbID, LibraryTitle: "Series", Edition: edition, RatingKey: tmdbID + edition, Type: "show", Title: tmdbID, Year: 2020, Series: &models.MediaItemSeries{}}
		for _, season := range []int{0, 1, 2} {
			item.Series.Seasons = append(item.Series.Seasons, models.MediaItemSeason{SeasonNumber: season, Episodes: []models.MediaItemEpisode{{SeasonNumber: season, EpisodeNumber: 1}}})
		}
		setID := "set" + tmdbID + edition
		set := models.DBPosterSetDetail{
			PosterSet:     models.PosterSet{BaseSetInfo: models.BaseSetInfo{ID: setID, Type: "show", Title: setID, Creator: "creator"}},
			SelectedTypes: models.SelectedTypes{Poster: true, Titlecard: selected},
		}
		for _, season := range seasons {
			image := card(setID, season, 1)
			image.ItemTMDB_ID = tmdbID
			set.Images = append(set.Images, image)
		}
		if Err := db.UpsertSavedItem(ctx, models.DBSavedItem{MediaItem: item, PosterSets: []models.DBPosterSetDetail{set}}); Err.Message != "" {
			t.Fatal(Err.Message)
		}
		return item
	}
	save("all", "", true, 1, 2) // Only the special has none
	save("some", "", true, 1)
	save("not selected", "", false, 1, 2)
	save("editions", "", true, 1, 2)
	save("editions", "Extended", true, 1)
	standalone := save("standalone", "", true, 1)
	if Err := SaveAsset(ctx, standalone, models.QueuedAsset{StandaloneAsset: models.StandaloneAsset{ImageFile: card("a", 2, 1)}}, time.Time{}); Err.Message != "" {
		t.Fatal(Err.Message)
	}

	shows, Err := ShowsWithoutEveryTitlecard(ctx)
	if Err.Message != "" {
		t.Fatal(Err.Message)
	}
	got := []string{}
	for _, show := range shows {
		got = append(got, show.TMDB_ID+"|"+show.Edition)
	}
	slices.Sort(got)
	if want := []string{"editions|Extended", "not selected|", "some|"}; !slices.Equal(got, want) {
		t.Errorf("shows = %v, want %v", got, want)
	}
}

func TestShowsWithoutEverySeasonPoster(t *testing.T) {
	db := openTestMediaDB(t)
	previousClient := Client
	t.Cleanup(func() { Client = previousClient })
	Client = db
	ctx := testContext()

	poster := func(setID string, season int) models.ImageFile {
		return models.ImageFile{ID: setID + time.Duration(season).String(), Type: "season_poster", SeasonNumber: &season}
	}
	// Each show has seasons 0, 1 and 2
	save := func(tmdbID, edition string, selected bool, seasons ...int) models.MediaItem {
		t.Helper()
		item := models.MediaItem{TMDB_ID: tmdbID, LibraryTitle: "Series", Edition: edition, RatingKey: tmdbID + edition, Type: "show", Title: tmdbID, Year: 2020, Series: &models.MediaItemSeries{}}
		for _, season := range []int{0, 1, 2} {
			item.Series.Seasons = append(item.Series.Seasons, models.MediaItemSeason{SeasonNumber: season, Episodes: []models.MediaItemEpisode{{SeasonNumber: season, EpisodeNumber: 1}}})
		}
		setID := "set" + tmdbID + edition
		set := models.DBPosterSetDetail{
			PosterSet:     models.PosterSet{BaseSetInfo: models.BaseSetInfo{ID: setID, Type: "show", Title: setID, Creator: "creator"}},
			SelectedTypes: models.SelectedTypes{Poster: true, SeasonPoster: selected},
		}
		for _, season := range seasons {
			image := poster(setID, season)
			image.ItemTMDB_ID = tmdbID
			set.Images = append(set.Images, image)
		}
		if Err := db.UpsertSavedItem(ctx, models.DBSavedItem{MediaItem: item, PosterSets: []models.DBPosterSetDetail{set}}); Err.Message != "" {
			t.Fatal(Err.Message)
		}
		return item
	}
	save("all", "", true, 1, 2) // Only the specials have none
	save("some", "", true, 1)
	save("not selected", "", false, 1, 2)
	save("editions", "", true, 1, 2)
	save("editions", "Extended", true, 1)
	standalone := save("standalone", "", true, 1)
	if Err := SaveAsset(ctx, standalone, models.QueuedAsset{StandaloneAsset: models.StandaloneAsset{ImageFile: poster("a", 2)}}, time.Time{}); Err.Message != "" {
		t.Fatal(Err.Message)
	}

	shows, Err := ShowsWithoutEverySeasonPoster(ctx)
	if Err.Message != "" {
		t.Fatal(Err.Message)
	}
	got := []string{}
	for _, show := range shows {
		got = append(got, show.TMDB_ID+"|"+show.Edition)
	}
	slices.Sort(got)
	if want := []string{"editions|Extended", "not selected|", "some|"}; !slices.Equal(got, want) {
		t.Errorf("shows = %v, want %v", got, want)
	}
}
