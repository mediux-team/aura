package database

import (
	"aura/models"
	"slices"
	"testing"
	"time"
)

func TestSavedAssets(t *testing.T) {
	db := openTestMediaDB(t)
	previousClient := Client
	Client = db
	t.Cleanup(func() { Client = previousClient })
	ctx := testContext()

	show := models.MediaItem{TMDB_ID: "302118", LibraryTitle: "Shows", Type: "show", Title: "I Kill the Bear", Year: 2025}
	two := 2
	seasonPoster := func(id, creator string, modified time.Time) models.QueuedAsset {
		return models.QueuedAsset{
			StandaloneAsset: models.StandaloneAsset{ImageFile: models.ImageFile{ID: id, Type: "season_poster", SeasonNumber: &two, Modified: modified, Extension: "jpg"}, Creator: creator},
			AutoDownload:    true,
		}
	}
	first := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	if Err := SaveAsset(ctx, show, seasonPoster("a1", "sharivari", first), time.Time{}); Err.Message != "" {
		t.Fatal(Err.Message)
	}
	squareArt := models.QueuedAsset{StandaloneAsset: models.StandaloneAsset{ImageFile: models.ImageFile{ID: "sq", Type: "square_art", Modified: first}, Creator: "sharivari"}}
	if Err := SaveAsset(ctx, show, squareArt, time.Time{}); Err.Message != "" {
		t.Fatal(Err.Message)
	}

	// A newer image for the same spot replaces the saved one
	if Err := SaveAsset(ctx, show, seasonPoster("a2", "willtong93", first.Add(time.Hour)), time.Time{}); Err.Message != "" {
		t.Fatal(Err.Message)
	}
	saved, Err := ListSavedAssets(ctx, SavedAssetsFilter{TMDB_ID: "302118"})
	if Err.Message != "" {
		t.Fatal(Err.Message)
	}
	if len(saved) != 2 {
		t.Fatalf("saved = %+v, want the season poster and the square art", saved)
	}
	poster := saved[0]
	if poster.Type != "season_poster" || poster.ID != "a2" || poster.Creator != "willtong93" || poster.SeasonNumber == nil || *poster.SeasonNumber != 2 ||
		poster.EpisodeNumber != nil || !poster.AutoDownload || !poster.Modified.Equal(first.Add(time.Hour)) || poster.ItemTitle != "I Kill the Bear" {
		t.Errorf("season poster = %+v, want a2 for season 2 with Auto Download on", poster)
	}
	if saved[1].Type != "square_art" || saved[1].SeasonNumber != nil || saved[1].AutoDownload {
		t.Errorf("square art = %+v, want no season and Auto Download off", saved[1])
	}

	// Only Auto Download, and the other library is empty
	auto, _ := ListSavedAssets(ctx, SavedAssetsFilter{AutoDownload: true})
	other, _ := ListSavedAssets(ctx, SavedAssetsFilter{LibraryTitle: "4K Shows"})
	if len(auto) != 1 || len(other) != 0 {
		t.Errorf("auto = %d, other library = %d, want 1 and 0", len(auto), len(other))
	}

	// Removed, then saved again
	if Err := MarkSavedAssetRemoved(ctx, poster.RowID); Err.Message != "" {
		t.Fatal(Err.Message)
	}
	saved, _ = ListSavedAssets(ctx, SavedAssetsFilter{AutoDownload: true})
	if !saved[0].Removed {
		t.Errorf("saved = %+v, want it marked removed", saved[0])
	}
	if Err := SaveAsset(ctx, show, seasonPoster("a3", "willtong93", first.Add(2*time.Hour)), time.Time{}); Err.Message != "" {
		t.Fatal(Err.Message)
	}
	saved, _ = ListSavedAssets(ctx, SavedAssetsFilter{AutoDownload: true})
	if saved[0].Removed || saved[0].ID != "a3" {
		t.Errorf("saved = %+v, want a3 and no longer removed", saved[0])
	}

	// Auto Download off, then deleted
	if Err := SetSavedAssetsAutoDownload(ctx, []int64{saved[0].RowID}, false); Err.Message != "" {
		t.Fatal(Err.Message)
	}
	if auto, _ := ListSavedAssets(ctx, SavedAssetsFilter{AutoDownload: true}); len(auto) != 0 {
		t.Errorf("auto = %+v, want none", auto)
	}
	all, _ := ListSavedAssets(ctx, SavedAssetsFilter{})
	rows := []int64{}
	for _, asset := range all {
		rows = append(rows, asset.RowID)
	}
	if Err := DeleteSavedAssets(ctx, rows); Err.Message != "" {
		t.Fatal(Err.Message)
	}
	if left, _ := ListSavedAssets(ctx, SavedAssetsFilter{}); len(left) != 0 {
		t.Errorf("left = %+v, want none", left)
	}
}

func TestListSavedSetImages(t *testing.T) {
	db := openTestMediaDB(t)
	previousClient := Client
	Client = db
	t.Cleanup(func() { Client = previousClient })
	ctx := testContext()

	show := models.MediaItem{TMDB_ID: "1", LibraryTitle: "TV", RatingKey: "show", Type: "show", Title: "Show",
		Series: &models.MediaItemSeries{Seasons: []models.MediaItemSeason{
			{SeasonNumber: 1, Episodes: []models.MediaItemEpisode{{SeasonNumber: 1, EpisodeNumber: 1}}},
		}}}
	set := models.DBPosterSetDetail{
		SelectedTypes: models.SelectedTypes{Poster: true, SeasonPoster: true, Titlecard: true},
		PosterSet: models.PosterSet{
			BaseSetInfo: models.BaseSetInfo{ID: "41488", Type: "show", Title: "Show Set", Creator: "sharivari"},
			Images: []models.ImageFile{
				{ID: "poster", Type: "poster"},
				{ID: "backdrop", Type: "backdrop"},
				{ID: "season-1", Type: "season_poster", SeasonNumber: new(1)},
				{ID: "season-2", Type: "season_poster", SeasonNumber: new(2)},
				{ID: "card", Type: "titlecard", SeasonNumber: new(1), EpisodeNumber: new(1)},
			},
		},
	}
	if Err := db.UpsertSavedItem(ctx, models.DBSavedItem{MediaItem: show, PosterSets: []models.DBPosterSetDetail{set}}); Err.Message != "" {
		t.Fatal(Err.Message)
	}
	images, Err := ListSavedSetImages(ctx, "1", "TV", "")
	if Err.Message != "" {
		t.Fatal(Err.Message)
	}
	// The backdrop isn't selected and season 2 isn't in the library
	spots := []string{}
	for _, image := range images {
		if image.SetID != "41488" || image.SetType != "show" || image.Creator != "sharivari" {
			t.Errorf("image = %+v, want it from sharivari's set 41488", image)
		}
		spots = append(spots, models.ImageSpot(models.ImageFile{Type: image.Type, SeasonNumber: image.SeasonNumber, EpisodeNumber: image.EpisodeNumber}))
	}
	if want := []string{"poster|-|-", "season_poster|1|-", "titlecard|1|1"}; !slices.Equal(spots, want) {
		t.Errorf("spots = %v, want %v", spots, want)
	}

	// Another library and edition have none
	for _, other := range [][2]string{{"4K TV", ""}, {"TV", "Extended"}} {
		if images, _ := ListSavedSetImages(ctx, "1", other[0], other[1]); len(images) != 0 {
			t.Errorf("library %q edition %q = %+v, want none", other[0], other[1], images)
		}
	}
}
