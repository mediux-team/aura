package database

import (
	"aura/cache"
	"aura/models"
	"slices"
	"testing"
	"time"
)

// Set B's season art matches Season 1, but its only titlecard is for Season 2.
func TestAllSavedSetsMissingTypes(t *testing.T) {
	db := openTestMediaDB(t)
	previousClient, previousStore := Client, cache.LibraryStore
	t.Cleanup(func() { Client, cache.LibraryStore = previousClient, previousStore })
	Client = db
	cache.LibraryStore = cache.Cache_NewLibraryCache()
	ctx := testContext()

	set := func(id string, has, waits models.SelectedTypes) models.DBPosterSetDetail {
		return models.DBPosterSetDetail{PosterSet: models.PosterSet{BaseSetInfo: models.BaseSetInfo{ID: id, Type: "show", Title: id, Creator: id}, Images: imagesOfTypes(id, "2", has)}, SelectedTypes: has.Or(waits)}
	}
	save := func(tmdbID string, sets ...models.DBPosterSetDetail) {
		t.Helper()
		item := models.DBSavedItem{
			MediaItem: models.MediaItem{TMDB_ID: tmdbID, LibraryTitle: "Series", RatingKey: tmdbID, Type: "show", Title: "Show " + tmdbID, Year: 2020,
				Series: &models.MediaItemSeries{Seasons: []models.MediaItemSeason{
					{SeasonNumber: 1, Episodes: []models.MediaItemEpisode{{SeasonNumber: 1, EpisodeNumber: 1}}},
				}}},
			PosterSets: sets,
		}
		if Err := db.UpsertSavedItem(ctx, item); Err.Message != "" {
			t.Fatal(Err.Message)
		}
	}
	b := set("B", models.SelectedTypes{SeasonPoster: true, SeasonBackdrop: true}, models.SelectedTypes{Titlecard: true})
	for i := range b.Images {
		b.Images[i].SeasonNumber = new(1)
	}
	b.Images = append(b.Images, models.ImageFile{ID: "B-card", Type: "titlecard", SeasonNumber: new(2), EpisodeNumber: new(1)})
	save("2", set("A", models.SelectedTypes{Poster: true, Backdrop: true}, models.SelectedTypes{Logo: true, SquareArt: true}), b)
	// An ignored item has no recommended sets
	save("3", set("C", models.SelectedTypes{Poster: true}, models.SelectedTypes{Logo: true}))
	exec(t, db.conn, `INSERT INTO IgnoredItems (tmdb_id, library_title, edition, mode) VALUES ('3', 'Series', '', 'always');`)

	saved, Err := AllSavedSets(ctx)
	if Err.Message != "" {
		t.Fatal(Err.Message)
	}
	if len(saved) != 1 {
		t.Fatalf("saved items = %v, want only the show that isn't ignored", saved)
	}
	key := ItemKey{TMDB_ID: "2", LibraryTitle: "Series"}
	if got, want := models.MissingTypes(saved[key]).Names(), []string{"logo", "square_art", "titlecard"}; !slices.Equal(got, want) {
		t.Errorf("missing types = %v, want %v", got, want)
	}
}

func TestReplaceRecommendedSets(t *testing.T) {
	db := openTestMediaDB(t)
	previousClient := Client
	t.Cleanup(func() { Client = previousClient })
	Client = db
	ctx := testContext()

	key := ItemKey{TMDB_ID: "2", LibraryTitle: "Series"}
	updated := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	logo := RecommendedSet{SetID: "10", SetType: "show", SetTitle: "Logos", Creator: "alpha", Fills: []string{"logo"},
		Image: &models.ImageFile{ID: "img", Type: "logo"}, FillImages: map[string]models.ImageFile{"logo": {ID: "logo-img", Type: "logo"}}, SetUpdatedAt: updated}
	square := RecommendedSet{SetID: "11", SetType: "show", SetTitle: "Square", Creator: "bravo", Fills: []string{"square_art"}}
	if Err := ReplaceRecommendedSets(ctx, key, []RecommendedSet{logo, square}); Err.Message != "" {
		t.Fatal(Err.Message)
	}
	// Found a while ago
	found := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	exec(t, db.conn, `UPDATE RecommendedSets SET found_at = ? WHERE set_id = '10';`, found)

	// The logo set is kept, the square art set is gone and a titlecard set is new
	titlecards := RecommendedSet{SetID: "12", SetType: "show", Creator: "charlie", Fills: []string{"titlecard"}}
	if Err := ReplaceRecommendedSets(ctx, key, []RecommendedSet{logo, titlecards}); Err.Message != "" {
		t.Fatal(Err.Message)
	}
	// Another item's sets aren't touched
	other := ItemKey{TMDB_ID: "3", LibraryTitle: "Series"}
	if Err := ReplaceRecommendedSets(ctx, other, []RecommendedSet{square}); Err.Message != "" {
		t.Fatal(Err.Message)
	}

	sets, Err := ListRecommendedSets(ctx)
	if Err.Message != "" {
		t.Fatal(Err.Message)
	}
	byID := map[string]RecommendedSet{}
	for _, set := range sets {
		byID[set.ItemKey.TMDB_ID+"|"+set.SetID] = set
	}
	if len(byID) != 3 {
		t.Fatalf("sets = %v, want 2|10, 2|12 and 3|11", byID)
	}
	got := byID["2|10"]
	if !got.FoundAt.Equal(found) || !got.SetUpdatedAt.Equal(updated) || got.Image == nil || got.Image.ID != "img" ||
		got.Creator != "alpha" || got.SetTitle != "Logos" || !slices.Equal(got.Fills, []string{"logo"}) || got.FillImages["logo"].ID != "logo-img" {
		t.Errorf("logo set = %+v, want it as saved, found %v", got, found)
	}
	if got := byID["2|12"]; got.FoundAt.Before(found) || got.Image != nil || !got.SetUpdatedAt.IsZero() || len(got.FillImages) != 0 {
		t.Errorf("titlecard set = %+v, want found now with no image or update", got)
	}
	if _, ok := byID["3|11"]; !ok {
		t.Error("the other item's set was removed")
	}

	// No sets clears the item
	if Err := ReplaceRecommendedSets(ctx, key, nil); Err.Message != "" {
		t.Fatal(Err.Message)
	}
	if n := count(t, db.conn, `SELECT COUNT(*) FROM RecommendedSets WHERE tmdb_id = '2';`); n != 0 {
		t.Errorf("rows after clearing = %d", n)
	}
}
