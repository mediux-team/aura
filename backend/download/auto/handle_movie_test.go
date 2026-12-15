package autodownload

import (
	"aura/logging"
	"aura/models"
	"context"
	"testing"
	"time"
)

// A movie's updated logo, new square art and new thumb are downloaded again, a type that isn't selected isn't
func TestHandleMovieChecksLogoAndSquareArt(t *testing.T) {
	old := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	updated := old.AddDate(0, 0, 5)
	image := func(id, imageType string, modified time.Time) models.ImageFile {
		return models.ImageFile{ID: id, Type: imageType, ItemTMDB_ID: "1005331", Modified: modified}
	}
	previous := getMovieSetByID
	t.Cleanup(func() { getMovieSetByID = previous })
	getMovieSetByID = func(ctx context.Context, setID, library, edition string) (models.SetRef, map[string]models.IncludedItem, logging.LogErrorInfo) {
		return models.SetRef{PosterSet: models.PosterSet{BaseSetInfo: models.BaseSetInfo{ID: setID, Type: "movie"}, Images: []models.ImageFile{
			image("p", "poster", old), image("l", "logo", updated), image("s", "square_art", updated), image("b", "backdrop", updated), image("t", "thumb", updated),
		}}}, nil, logging.LogErrorInfo{}
	}

	item := models.MediaItem{TMDB_ID: "1005331", Title: "Carry-On", LibraryTitle: "Movies", RatingKey: "1", Type: "movie"}
	set := models.DBPosterSetDetail{
		PosterSet:     models.PosterSet{BaseSetInfo: models.BaseSetInfo{ID: "1", Type: "movie"}, Images: []models.ImageFile{image("p", "poster", old), image("l", "logo", old)}},
		SelectedTypes: models.SelectedTypes{Poster: true, Logo: true, SquareArt: true, Thumb: true},
		AutoDownload:  true,
	}
	set.LastDownloaded = old.AddDate(0, 0, 1)
	_, updates := handleMovie(testContext(), item, models.DBSavedItem{MediaItem: item, PosterSets: []models.DBPosterSetDetail{set}})
	got := map[string]string{}
	for _, update := range updates {
		for _, queued := range update.OnlyImages {
			got[queued.Type] = queued.ReasonTitle
		}
	}
	if len(got) != 3 || got["logo"] != "Image Updated" || got["square_art"] != "New Image in Set" || got["thumb"] != "New Image in Set" {
		t.Errorf("queued = %v, want the updated logo, the new square art and the new thumb", got)
	}

	// A set with only a logo selected is still checked
	set.SelectedTypes = models.SelectedTypes{Logo: true}
	if _, updates = handleMovie(testContext(), item, models.DBSavedItem{MediaItem: item, PosterSets: []models.DBPosterSetDetail{set}}); len(updates) != 1 {
		t.Errorf("a logo only set wasn't checked, updates = %+v", updates)
	}
}
