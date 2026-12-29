package database

import (
	"aura/models"
	"testing"
)

// Only the file info of the saved seasons and episodes changes, a new episode isn't added and a missing one isn't removed
func TestUpdateMediaItemFiles(t *testing.T) {
	db := openTestMediaDB(t)
	movieID := seedMediaItem(t, db.conn, "1", "Movies", "", "100", "movie", 1)
	exec(t, db.conn, `INSERT INTO Movies (media_item_id, path, size, duration) VALUES (?, '/old.mp4', 1, 1);`, movieID)
	otherID := seedMediaItem(t, db.conn, "1", "4K Movies", "", "101", "movie", 1)
	exec(t, db.conn, `INSERT INTO Movies (media_item_id, path, size, duration) VALUES (?, '/4k.mkv', 1, 1);`, otherID)
	showID := seedMediaItem(t, db.conn, "2", "Series", "", "200", "show", 2)
	exec(t, db.conn, `INSERT INTO Series (id, media_item_id, season_count, episode_count, location) VALUES (5, ?, 1, 2, '/tv/Show');`, showID)
	exec(t, db.conn, `INSERT INTO Seasons (id, series_id, rating_key, season_number, episode_count) VALUES (6, 5, 's1', 1, 2);`)
	exec(t, db.conn, `INSERT INTO Episodes (season_id, rating_key, episode_number, title, path, size, duration) VALUES (6, 'e1', 1, 'One', '1.mp4', 1, 1), (6, 'e2', 2, 'Two', '2.mp4', 1, 1);`)

	movie := models.MediaItem{TMDB_ID: "1", LibraryTitle: "Movies", RatingKey: "102", Type: "movie",
		Movie: &models.MediaItemMovie{File: models.MediaItemFile{Path: "/new.mkv", Size: 2, Duration: 3}}}
	show := models.MediaItem{TMDB_ID: "2", LibraryTitle: "Series", RatingKey: "201", Type: "show",
		Series: &models.MediaItemSeries{Location: "/tv2/Show", Seasons: []models.MediaItemSeason{
			{SeasonNumber: 1, RatingKey: "s1b", Episodes: []models.MediaItemEpisode{
				{SeasonNumber: 1, EpisodeNumber: 1, RatingKey: "e1b", File: models.MediaItemFile{Path: "1.mkv", Size: 2, Duration: 3}},
				{SeasonNumber: 1, EpisodeNumber: 3, RatingKey: "e3", File: models.MediaItemFile{Path: "3.mkv", Size: 2, Duration: 3}}}},
			{SeasonNumber: 2, RatingKey: "s2"}}}}
	for _, item := range []models.MediaItem{movie, show} {
		if Err := db.UpdateMediaItemFiles(testContext(), item); Err.Message != "" {
			t.Fatal(Err.Message)
		}
	}

	for name, query := range map[string]string{
		"the movie's file":          `SELECT COUNT(*) FROM Movies m JOIN MediaItems mi ON mi.id = m.media_item_id WHERE mi.rating_key = '102' AND m.path = '/new.mkv' AND m.size = 2 AND m.duration = 3;`,
		"the other library's movie": `SELECT COUNT(*) FROM Movies m JOIN MediaItems mi ON mi.id = m.media_item_id WHERE mi.rating_key = '101' AND m.path = '/4k.mkv';`,
		"the show's folder":         `SELECT COUNT(*) FROM Series WHERE location = '/tv2/Show';`,
		"the only season":           `SELECT COUNT(*) FROM Seasons WHERE (SELECT COUNT(*) FROM Seasons) = 1 AND rating_key = 's1b';`,
		"the changed episode":       `SELECT COUNT(*) FROM Episodes WHERE rating_key = 'e1b' AND path = '1.mkv' AND size = 2 AND duration = 3 AND title = 'One';`,
		"the episode that's gone":   `SELECT COUNT(*) FROM Episodes WHERE rating_key = 'e2' AND path = '2.mp4';`,
		"no episode was added":      `SELECT COUNT(*) = 2 FROM Episodes;`,
	} {
		if n := count(t, db.conn, query); n != 1 {
			t.Errorf("%s: rows = %d, want 1", name, n)
		}
	}

	if Err := db.UpdateMediaItemFiles(testContext(), models.MediaItem{TMDB_ID: "9", LibraryTitle: "Movies"}); Err.Message == "" {
		t.Error("an item that isn't saved should be an error")
	}
}
