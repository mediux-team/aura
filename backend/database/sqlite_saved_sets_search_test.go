package database

import (
	"aura/models"
	"testing"
	"time"
)

func TestGetAllSavedSetsSearchIgnoresAccents(t *testing.T) {
	db := openTestMediaDB(t)
	previousClient := Client
	Client = db
	t.Cleanup(func() { Client = previousClient })

	item := models.DBSavedItem{
		MediaItem: models.MediaItem{TMDB_ID: "126308", LibraryTitle: "Series", RatingKey: "1", Type: "show", Title: "Shōgun", Year: 2024, Series: &models.MediaItemSeries{}},
		PosterSets: []models.DBPosterSetDetail{{
			PosterSet:      models.PosterSet{BaseSetInfo: models.BaseSetInfo{ID: "10", Type: "show", Title: "Set", Creator: "creator"}},
			LastDownloaded: time.Now(), SelectedTypes: models.SelectedTypes{Poster: true},
		}},
	}
	if Err := db.UpsertSavedItem(testContext(), item); Err.Message != "" {
		t.Fatal(Err.Message)
	}

	for search, want := range map[string]int{"shogun": 1, "Shōgun": 1, "SHO": 1, "shgun": 0, "%z": 0} {
		out, Err := db.GetAllSavedSets(testContext(), models.DBFilter{ItemTitle: search, ItemsPerPage: -1})
		if Err.Message != "" || out.Total != want || len(out.Items) != want {
			t.Errorf("%q = %d items, total %d, want %d, %s", search, len(out.Items), out.Total, want, Err.Message)
		}
	}
}
