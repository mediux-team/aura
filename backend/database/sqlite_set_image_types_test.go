package database

import (
	"aura/models"
	"database/sql"
	"strings"
	"testing"
	"time"
)

func TestMovieAndCollectionSetsHaveNoSeasonImages(t *testing.T) {
	db := openTestMediaDB(t)
	ctx := testContext()
	all := models.SelectedTypesFrom(models.ItemImageTypes)
	set := func(id, setType string) models.DBPosterSetDetail {
		return models.DBPosterSetDetail{PosterSet: models.PosterSet{BaseSetInfo: models.BaseSetInfo{ID: id, Type: setType, Title: id, Creator: "creator"}}, SelectedTypes: all}
	}
	item := models.DBSavedItem{
		MediaItem: models.MediaItem{TMDB_ID: "1", LibraryTitle: "Movies", RatingKey: "1", Type: "movie", Title: "Movie", Year: 2020,
			Movie: &models.MediaItemMovie{File: models.MediaItemFile{Path: "/movies/Movie.mkv"}}},
		PosterSets: []models.DBPosterSetDetail{set("movieSet", "movie"), set("collectionSet", "collection")},
	}
	show := models.DBSavedItem{
		MediaItem: models.MediaItem{TMDB_ID: "2", LibraryTitle: "Series", RatingKey: "2", Type: "show", Title: "Show", Year: 2020,
			Series: &models.MediaItemSeries{}},
		PosterSets: []models.DBPosterSetDetail{set("showSet", "show")},
	}

	// Saved sets
	for _, saved := range []models.DBSavedItem{item, show} {
		if Err := db.UpsertSavedItem(ctx, saved); Err.Message != "" {
			t.Fatal(Err.Message)
		}
	}
	rows, err := db.conn.Query(`SELECT ps.set_id, si.poster_selected, si.backdrop_selected, si.season_poster_selected, si.season_backdrop_selected, si.titlecard_selected,
si.logo_selected, si.square_art_selected, si.thumb_selected
FROM SavedItems si JOIN PosterSets ps ON ps.id = si.poster_set_id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var setID string
		var poster, backdrop, season, seasonBackdrop, titlecard, logo, square, thumb bool
		if err := rows.Scan(&setID, &poster, &backdrop, &season, &seasonBackdrop, &titlecard, &logo, &square, &thumb); err != nil {
			t.Fatal(err)
		}
		showSet := setID == "showSet"
		// Movies and collections keep their thumb, only shows have season images and titlecards
		if !poster || !backdrop || !logo || !square || !thumb || season != showSet || seasonBackdrop != showSet || titlecard != showSet {
			t.Errorf("%s saved poster=%v backdrop=%v logo=%v square=%v thumb=%v season=%v seasonBackdrop=%v titlecard=%v", setID, poster, backdrop, logo, square, thumb, season, seasonBackdrop, titlecard)
		}
	}

	// Download Queue jobs
	if _, Err := db.EnqueueDownloadQueueJob(ctx, item); Err.Message != "" {
		t.Fatal(Err.Message)
	}
	jobs, Err := db.GetAllDownloadQueueJobs(ctx)
	if Err.Message != "" || len(jobs) != 1 {
		t.Fatalf("jobs = %d %s", len(jobs), Err.Message)
	}
	for _, set := range jobs[0].Payload.PosterSets {
		if set.SelectedTypes != (models.SelectedTypes{Poster: true, Backdrop: true, Logo: true, SquareArt: true, Thumb: true}) {
			t.Errorf("queued %s set = %+v, want poster, backdrop, logo and square art", set.Type, set.SelectedTypes)
		}
	}
	// The caller's item isn't changed
	if !item.PosterSets[0].SelectedTypes.Titlecard {
		t.Error("queueing changed the caller's selected types")
	}
}

func TestSavedSetAutoUpgradeSetting(t *testing.T) {
	db := openTestMediaDB(t)
	ctx := testContext()
	// Each set owns its own image type, a set without one isn't saved
	set := func(id string, keep bool, types models.SelectedTypes) models.DBPosterSetDetail {
		return models.DBPosterSetDetail{PosterSet: models.PosterSet{BaseSetInfo: models.BaseSetInfo{ID: id, Type: "movie", Title: id, Creator: "creator"}},
			SelectedTypes: types, NoAutoUpgrade: keep}
	}
	item := models.DBSavedItem{
		MediaItem: models.MediaItem{TMDB_ID: "1", LibraryTitle: "Movies", RatingKey: "1", Type: "movie", Title: "Movie", Year: 2020,
			Movie: &models.MediaItemMovie{File: models.MediaItemFile{Path: "/movies/Movie.mkv"}}},
		PosterSets: []models.DBPosterSetDetail{set("kept", true, models.SelectedTypes{Poster: true}), set("upgradable", false, models.SelectedTypes{Backdrop: true})},
	}
	if Err := db.UpsertSavedItem(ctx, item); Err.Message != "" {
		t.Fatal(Err.Message)
	}
	keep := func() map[string]bool {
		t.Helper()
		out, Err := db.GetAllSavedSets(ctx, models.DBFilter{ItemsPerPage: -1})
		if Err.Message != "" || len(out.Items) != 1 {
			t.Fatalf("saved = %d %s", len(out.Items), Err.Message)
		}
		got := map[string]bool{}
		for _, set := range out.Items[0].PosterSets {
			got[set.ID] = set.NoAutoUpgrade
		}
		return got
	}
	if got := keep(); len(got) != 2 || !got["kept"] || got["upgradable"] {
		t.Errorf("auto upgrade off = %v", got)
	}

	// A replaced set is removed and the item keeps its other sets
	if Err := db.DeletePosterSetForMediaItem(ctx, "1", "Movies", "", "upgradable"); Err.Message != "" {
		t.Fatal(Err.Message)
	}
	if got := keep(); len(got) != 1 || !got["kept"] {
		t.Errorf("after removing a set = %v", got)
	}
}

func TestSavingASetMovesOnlyItsTypes(t *testing.T) {
	db := openTestMediaDB(t)
	ctx := testContext()
	set := func(id string, types models.SelectedTypes) models.DBPosterSetDetail {
		images := imagesOfTypes(id, "2", types)
		for i := range images {
			if images[i].Type == "titlecard" {
				images[i].SeasonNumber, images[i].EpisodeNumber = new(1), new(1)
			}
		}
		return models.DBPosterSetDetail{PosterSet: models.PosterSet{BaseSetInfo: models.BaseSetInfo{ID: id, Type: "show", Title: id, Creator: id}, Images: images}, SelectedTypes: types}
	}
	series := &models.MediaItemSeries{Seasons: []models.MediaItemSeason{
		{SeasonNumber: 1, Episodes: []models.MediaItemEpisode{{SeasonNumber: 1, EpisodeNumber: 1}}},
	}}
	save := func(sets ...models.DBPosterSetDetail) map[string]models.SelectedTypes {
		t.Helper()
		item := models.DBSavedItem{
			MediaItem:  models.MediaItem{TMDB_ID: "2", LibraryTitle: "Series", RatingKey: "2", Type: "show", Title: "Show", Year: 2020, Series: series},
			PosterSets: sets,
		}
		if Err := db.UpsertSavedItem(ctx, item); Err.Message != "" {
			t.Fatal(Err.Message)
		}
		out, Err := db.GetAllSavedSets(ctx, models.DBFilter{ItemsPerPage: -1})
		if Err.Message != "" || len(out.Items) != 1 {
			t.Fatalf("saved = %d %s", len(out.Items), Err.Message)
		}
		got := map[string]models.SelectedTypes{}
		for _, saved := range out.Items[0].PosterSets {
			got[saved.ID] = saved.SelectedTypes
		}
		return got
	}

	save(set("old", models.SelectedTypes{Poster: true, Titlecard: true}))

	// The new set takes the poster, the old set keeps its titlecards
	got := save(set("new", models.SelectedTypes{Poster: true}))
	if len(got) != 2 || got["old"] != (models.SelectedTypes{Titlecard: true}) || got["new"] != (models.SelectedTypes{Poster: true}) {
		t.Errorf("after the poster moved = %+v", got)
	}

	// Once the titlecards move too, the old set has nothing left and is removed
	got = save(set("new", models.SelectedTypes{Poster: true, Titlecard: true}))
	if len(got) != 1 || got["new"] != (models.SelectedTypes{Poster: true, Titlecard: true}) {
		t.Errorf("after the titlecards moved = %+v", got)
	}
}

func TestLogoPickMovesToAnotherSet(t *testing.T) {
	db := openTestMediaDB(t)
	ctx := testContext()
	set := func(id string, types models.SelectedTypes) models.DBPosterSetDetail {
		return models.DBPosterSetDetail{PosterSet: models.PosterSet{BaseSetInfo: models.BaseSetInfo{ID: id, Type: "show", Title: id, Creator: "creator"}, Images: imagesOfTypes(id, "302118", types)}, SelectedTypes: types}
	}
	item := models.DBSavedItem{
		MediaItem: models.MediaItem{TMDB_ID: "302118", LibraryTitle: "Series", RatingKey: "1", Type: "show", Title: "I Kill the Bear", Year: 2026,
			Series: &models.MediaItemSeries{}},
		PosterSets: []models.DBPosterSetDetail{set("a", models.SelectedTypes{Poster: true, Logo: true, SquareArt: true})},
	}
	if Err := db.UpsertSavedItem(ctx, item); Err.Message != "" {
		t.Fatal(Err.Message)
	}
	_, _, sets, Err := db.CheckIfMediaItemExists(ctx, "302118", "Series", "")
	if Err.Message != "" || len(sets) != 1 || sets[0].SelectedTypes != (models.SelectedTypes{Poster: true, Logo: true, SquareArt: true}) {
		t.Fatalf("saved = %+v %s", sets, Err.Message)
	}

	// Set b takes the logo, set a keeps its poster and square art
	item.PosterSets = []models.DBPosterSetDetail{set("b", models.SelectedTypes{Logo: true})}
	if Err := db.UpsertSavedItem(ctx, item); Err.Message != "" {
		t.Fatal(Err.Message)
	}
	_, _, sets, _ = db.CheckIfMediaItemExists(ctx, "302118", "Series", "")
	got := map[string]models.SelectedTypes{}
	for _, s := range sets {
		got[s.ID] = s.SelectedTypes
	}
	if got["a"] != (models.SelectedTypes{Poster: true, SquareArt: true}) || got["b"] != (models.SelectedTypes{Logo: true}) {
		t.Errorf("after moving the logo = %+v", got)
	}

	// A set left with only square art is still saved, one with nothing is removed
	item.PosterSets = []models.DBPosterSetDetail{set("c", models.SelectedTypes{Poster: true, Logo: true})}
	if Err := db.UpsertSavedItem(ctx, item); Err.Message != "" {
		t.Fatal(Err.Message)
	}
	_, _, sets, _ = db.CheckIfMediaItemExists(ctx, "302118", "Series", "")
	got = map[string]models.SelectedTypes{}
	for _, s := range sets {
		got[s.ID] = s.SelectedTypes
	}
	if _, kept := got["b"]; kept || got["a"] != (models.SelectedTypes{SquareArt: true}) || len(got) != 2 {
		t.Errorf("after set c = %+v, want a with square art and c", got)
	}
}

// A set's logo, square art and thumb images are saved with it
func TestSaveLogoAndSquareArtImages(t *testing.T) {
	db := openTestMediaDB(t)
	ctx := testContext()
	modified := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)
	images := []models.ImageFile{}
	for _, imageType := range []string{"poster", "backdrop", "logo", "square_art", "thumb"} {
		images = append(images, models.ImageFile{ID: imageType + "-1", Type: imageType, ItemTMDB_ID: "1005331", Modified: modified})
	}
	item := models.DBSavedItem{
		MediaItem: models.MediaItem{TMDB_ID: "1005331", LibraryTitle: "Movies", RatingKey: "1", Type: "movie", Title: "Carry-On", Year: 2024,
			Movie: &models.MediaItemMovie{}},
		PosterSets: []models.DBPosterSetDetail{{
			PosterSet:     models.PosterSet{BaseSetInfo: models.BaseSetInfo{ID: "1", Type: "movie", Title: "Carry-On (2024) Set", Creator: "r3draid3r04"}, Images: images},
			SelectedTypes: models.SelectedTypes{Poster: true, Backdrop: true, Logo: true, SquareArt: true, Thumb: true},
		}},
	}
	if Err := db.UpsertSavedItem(ctx, item); Err.Message != "" {
		t.Fatal(Err.Message)
	}
	if n := count(t, db.conn, `SELECT COUNT(*) FROM ImageFiles WHERE image_type IN ('logo', 'square_art', 'thumb');`); n != 3 {
		t.Errorf("saved %d logo, square art and thumb images, want 3", n)
	}

	// A show's season backdrops, specials too
	number := func(n int) *int { return &n }
	show := models.DBSavedItem{
		MediaItem: models.MediaItem{TMDB_ID: "95396", LibraryTitle: "Series", RatingKey: "2", Type: "show", Title: "Severance", Year: 2022,
			Series: &models.MediaItemSeries{Seasons: []models.MediaItemSeason{{SeasonNumber: 0}, {SeasonNumber: 1}}}},
		PosterSets: []models.DBPosterSetDetail{{
			PosterSet: models.PosterSet{BaseSetInfo: models.BaseSetInfo{ID: "2", Type: "show", Title: "Severance (2022) Set", Creator: "willtong93"}, Images: []models.ImageFile{
				{ID: "sb0", Type: "season_backdrop", SeasonNumber: number(0), ItemTMDB_ID: "95396", Modified: modified},
				{ID: "sb1", Type: "season_backdrop", SeasonNumber: number(1), ItemTMDB_ID: "95396", Modified: modified},
			}},
			SelectedTypes: models.SelectedTypes{SeasonBackdrop: true},
		}},
	}
	if Err := db.UpsertSavedItem(ctx, show); Err.Message != "" {
		t.Fatal(Err.Message)
	}
	if n := count(t, db.conn, `SELECT COUNT(*) FROM ImageFiles WHERE image_type = 'season_backdrop';`); n != 2 {
		t.Errorf("saved %d season backdrops, want 2", n)
	}
}

// An older ImageFiles table is remade to take every image type, keeping its rows and indexes
func TestRebuildImageFilesTable(t *testing.T) {
	older := []struct {
		check   string
		renamed bool // Saved as CREATE TABLE "ImageFiles", like after a beta's rebuild
	}{
		{"CHECK (image_type IN ('poster','backdrop','season_poster','titlecard'))", false},
		{"CHECK (image_type IN ('poster','backdrop','logo','square_art','season_poster','titlecard'))", false},
		{"CHECK (image_type IN ('poster','backdrop','logo','square_art','season_poster','titlecard'))", true},
	}
	for _, tc := range older {
		check := tc.check
		db := openTestMediaDB(t)
		ctx := testContext()
		var table string
		if err := db.conn.QueryRow(`SELECT sql FROM sqlite_master WHERE name = 'ImageFiles';`).Scan(&table); err != nil {
			t.Fatal(err)
		}
		exec(t, db.conn, `PRAGMA foreign_keys = OFF;`)
		exec(t, db.conn, `DROP TABLE ImageFiles;`)
		if tc.renamed {
			exec(t, db.conn, strings.Replace(strings.Replace(table, imageFileTypes, check, 1), "CREATE TABLE ImageFiles", "CREATE TABLE ImageFiles_beta", 1))
			exec(t, db.conn, `ALTER TABLE ImageFiles_beta RENAME TO ImageFiles;`)
			if !strings.HasPrefix(stringValue(t, db.conn, `SELECT sql FROM sqlite_master WHERE name = 'ImageFiles';`), `CREATE TABLE "ImageFiles"`) {
				t.Fatal("the renamed table isn't saved in quotes")
			}
		} else {
			exec(t, db.conn, strings.Replace(table, imageFileTypes, check, 1))
		}
		exec(t, db.conn, `CREATE INDEX idx_imagefiles_set_type ON ImageFiles(poster_set_id, image_type);`)
		exec(t, db.conn, `INSERT INTO ImageFiles (poster_set_id, item_tmdb_id, image_id, image_type, image_last_updated) VALUES (1, '1', 'p', 'poster', ?);`, time.Now())
		thumb := `INSERT INTO ImageFiles (poster_set_id, item_tmdb_id, image_id, image_type, image_last_updated) VALUES (1, '1', 't', 'thumb', ?);`
		if _, err := db.conn.Exec(thumb, time.Now()); err == nil {
			t.Fatal("the old table took a thumb")
		}

		if Err := RebuildImageFilesTable(ctx, db.conn); Err.Message != "" {
			t.Fatal(Err.Message)
		}
		exec(t, db.conn, thumb, time.Now())
		exec(t, db.conn, `INSERT INTO ImageFiles (poster_set_id, item_tmdb_id, image_id, image_type, image_last_updated, image_season_number) VALUES (1, '1', 'sb', 'season_backdrop', ?, 1);`, time.Now())
		if n := count(t, db.conn, `SELECT COUNT(*) FROM ImageFiles;`); n != 3 {
			t.Errorf("rows = %d, want the poster kept, the thumb and the season backdrop", n)
		}
		if n := count(t, db.conn, `SELECT COUNT(*) FROM sqlite_master WHERE type = 'index' AND name = 'idx_imagefiles_set_type';`); n != 1 {
			t.Error("the index wasn't kept")
		}
		// A table that already takes them is left as it is
		if Err := RebuildImageFilesTable(ctx, db.conn); Err.Message != "" {
			t.Fatal(Err.Message)
		}
	}
}

// A v29 SavedItems table gets the new picks, and a special season poster pick becomes a season poster pick
func TestUpdateSavedItemsImageTypes(t *testing.T) {
	db := openTestMediaDB(t)
	ctx := testContext()
	exec(t, db.conn, `PRAGMA foreign_keys = OFF;`)
	exec(t, db.conn, `DROP TABLE SavedItems;`)
	exec(t, db.conn, `CREATE TABLE SavedItems (
    tmdb_id TEXT NOT NULL, library_title TEXT NOT NULL, edition TEXT NOT NULL DEFAULT '', poster_set_id INTEGER NOT NULL,
    poster_selected INTEGER NOT NULL DEFAULT 0, backdrop_selected INTEGER NOT NULL DEFAULT 0,
    season_poster_selected INTEGER NOT NULL DEFAULT 0, special_season_poster_selected INTEGER NOT NULL DEFAULT 0,
    titlecard_selected INTEGER NOT NULL DEFAULT 0,
    autodownload INTEGER NOT NULL DEFAULT 0, auto_add_new_collection_items INTEGER NOT NULL DEFAULT 0, no_auto_upgrade INTEGER NOT NULL DEFAULT 0,
    last_downloaded DATETIME NOT NULL, PRIMARY KEY (tmdb_id, library_title, edition, poster_set_id));`)
	insert := `INSERT INTO SavedItems (tmdb_id, library_title, poster_set_id, season_poster_selected, special_season_poster_selected, last_downloaded) VALUES (?, 'Series', 1, ?, ?, ?);`
	exec(t, db.conn, insert, "specials", 0, 1, time.Now())
	exec(t, db.conn, insert, "both", 1, 1, time.Now())
	exec(t, db.conn, insert, "neither", 0, 0, time.Now())

	for range 2 {
		if Err := UpdateSavedItemsImageTypes(ctx, db.conn); Err.Message != "" {
			t.Fatal(Err.Message)
		}
	}
	if n := count(t, db.conn, `SELECT COUNT(*) FROM pragma_table_info('SavedItems') WHERE name = 'special_season_poster_selected';`); n != 0 {
		t.Error("the special season poster column wasn't dropped")
	}
	if n := count(t, db.conn, `SELECT COUNT(*) FROM pragma_table_info('SavedItems') WHERE name IN ('logo_selected', 'square_art_selected', 'thumb_selected', 'season_backdrop_selected');`); n != 4 {
		t.Errorf("new columns = %d, want 4", n)
	}
	for tmdbID, want := range map[string]int{"specials": 1, "both": 1, "neither": 0} {
		if n := count(t, db.conn, `SELECT season_poster_selected FROM SavedItems WHERE tmdb_id = '`+tmdbID+`';`); n != want {
			t.Errorf("%s season poster = %d, want %d", tmdbID, n, want)
		}
	}
	// A new install's table is left as it is
	fresh := openTestMediaDB(t)
	if Err := UpdateSavedItemsImageTypes(ctx, fresh.conn); Err.Message != "" {
		t.Fatal(Err.Message)
	}
}

// Past downloads count their special season posters as season posters
func TestMergeSpecialsIntoSeasonPosters(t *testing.T) {
	db := openTestMediaDB(t)
	ctx := testContext()
	if n := count(t, db.conn, `SELECT COUNT(*) FROM sqlite_master WHERE name = 'DownloadEvents';`); n == 0 {
		t.Skip("no DownloadEvents table in the test database")
	}
	insert := func(imageTypes string) {
		exec(t, db.conn, `INSERT INTO DownloadEvents (tmdb_id, library_title, source, kind, image_types) VALUES ('1', 'Series', 'download_window', 'download', ?);`, imageTypes)
	}
	insert(`{"poster":1,"season_poster":2,"special_season_poster":1}`)
	insert(`{"special_season_poster":3}`)
	insert(`{"poster":1}`)

	if Err := MergeSpecialsIntoSeasonPosters(ctx, db.conn); Err.Message != "" {
		t.Fatal(Err.Message)
	}
	got := []string{}
	rows, err := db.conn.Query(`SELECT image_types FROM DownloadEvents ORDER BY rowid;`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var imageTypes string
		if err := rows.Scan(&imageTypes); err != nil {
			t.Fatal(err)
		}
		got = append(got, imageTypes)
	}
	want := []string{`{"poster":1,"season_poster":3}`, `{"season_poster":3}`, `{"poster":1}`}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("image types = %v, want %v", got, want)
	}
}

func stringValue(t *testing.T, conn *sql.DB, query string) (value string) {
	t.Helper()
	if err := conn.QueryRow(query).Scan(&value); err != nil {
		t.Fatal(err)
	}
	return value
}

// imagesOfTypes is an image of each selected type, as a saved set has
func imagesOfTypes(setID, tmdbID string, types models.SelectedTypes) []models.ImageFile {
	images := []models.ImageFile{}
	for _, imageType := range types.Names() {
		images = append(images, models.ImageFile{ID: setID + "-" + imageType, Type: imageType, ItemTMDB_ID: tmdbID})
	}
	return images
}
