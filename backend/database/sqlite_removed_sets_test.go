package database

import (
	"aura/models"
	"testing"
	"time"
)

func TestSetRemovedFromMediux(t *testing.T) {
	db := openTestMediaDB(t)
	previousClient := Client
	Client = db
	t.Cleanup(func() { Client = previousClient })
	ctx := testContext()

	save := func(tmdbID, title string, setIDs ...string) {
		t.Helper()
		item := models.DBSavedItem{MediaItem: models.MediaItem{TMDB_ID: tmdbID, LibraryTitle: "Movies", RatingKey: tmdbID, Type: "movie", Title: title, Year: 2020, Movie: &models.MediaItemMovie{}}}
		// One set has the poster and the other the backdrop
		for i, id := range setIDs {
			item.PosterSets = append(item.PosterSets, models.DBPosterSetDetail{
				PosterSet:      models.PosterSet{BaseSetInfo: models.BaseSetInfo{ID: id, Type: "movie", Title: title, Creator: "creator" + id}},
				LastDownloaded: time.Now(), SelectedTypes: models.SelectedTypes{Poster: i == 0, Backdrop: i == 1}, AutoDownload: true,
			})
		}
		if Err := db.UpsertSavedItem(ctx, item); Err.Message != "" {
			t.Fatal(Err.Message)
		}
	}
	save("1", "Dune", "10", "11")
	save("2", "Alien", "20")
	if Err := SaveCollectionImage(ctx, SavedCollection{LibraryTitle: "Movies", CollectionTitle: "Dune Collection", ImageType: "collection_poster", SetID: "10"}); Err.Message != "" {
		t.Fatal(Err.Message)
	}

	removed := func(filter models.DBFilter) []string {
		t.Helper()
		filter.RemovedOnly, filter.ItemsPerPage = true, -1
		out, Err := db.GetAllSavedSets(ctx, filter)
		if Err.Message != "" || out.Total != len(out.Items) {
			t.Fatalf("total = %d of %d, %s", len(out.Items), out.Total, Err.Message)
		}
		titles := []string{}
		for _, item := range out.Items {
			titles = append(titles, item.MediaItem.Title)
			for _, set := range item.PosterSets {
				if set.Removed != (set.ID == "10") {
					t.Errorf("set %s removed = %v", set.ID, set.Removed)
				}
			}
		}
		return titles
	}
	if got := removed(models.DBFilter{}); len(got) != 0 {
		t.Errorf("removed = %v, want none", got)
	}

	// Marked for the item and the collection saved from it
	if Err := SetRemovedFromMediux(ctx, "10", true); Err.Message != "" {
		t.Fatal(Err.Message)
	}
	if got := removed(models.DBFilter{}); len(got) != 1 || got[0] != "Dune" {
		t.Errorf("removed = %v, want Dune", got)
	}
	if saved, _ := ListSavedCollections(ctx); len(saved) != 1 || !saved[0].Removed {
		t.Errorf("saved collections = %+v, want it removed", saved)
	}
	// The creator filter is for the removed set, not the item's other set
	if got := removed(models.DBFilter{Creators: []string{"creator11"}}); len(got) != 0 {
		t.Errorf("removed sets by creator11 = %v, want none", got)
	}
	// Editing the item keeps the mark
	save("1", "Dune", "10", "11")
	if got := removed(models.DBFilter{}); len(got) != 1 {
		t.Errorf("removed after an edit = %v, want Dune", got)
	}

	// Back on MediUX
	if Err := SetRemovedFromMediux(ctx, "10", false); Err.Message != "" {
		t.Fatal(Err.Message)
	}
	if got := removed(models.DBFilter{}); len(got) != 0 {
		t.Errorf("removed = %v, want none", got)
	}
}
