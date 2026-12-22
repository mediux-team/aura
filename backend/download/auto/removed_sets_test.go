package autodownload

import (
	"aura/database"
	"aura/logging"
	"aura/mediux"
	"aura/models"
	"context"
	"maps"
	"strings"
	"testing"
	"time"
)

func TestRemovedSets(t *testing.T) {
	notFound := logging.LogErrorInfo{Message: "MediUX: Not found", Detail: map[string]any{"status_code": 404}}
	unavailable := logging.LogErrorInfo{Message: "MediUX returned 503", Detail: map[string]any{"status_code": 503}}
	answer := logging.LogErrorInfo{}
	saved := map[string]bool{}

	previousSave, previousShow, previousMovie, previousCollection := setRemovedFromMediux, getShowSetByID, getMovieSetByID, getMovieCollectionSetByID
	t.Cleanup(func() {
		setRemovedFromMediux, getShowSetByID, getMovieSetByID, getMovieCollectionSetByID = previousSave, previousShow, previousMovie, previousCollection
	})
	setRemovedFromMediux = func(_ context.Context, setID string, removed bool) logging.LogErrorInfo {
		saved[setID] = removed
		return logging.LogErrorInfo{}
	}
	set := func(id string) (models.SetRef, map[string]models.IncludedItem, logging.LogErrorInfo) {
		return models.SetRef{PosterSet: models.PosterSet{BaseSetInfo: models.BaseSetInfo{ID: id}}}, nil, answer
	}
	getShowSetByID = func(_ context.Context, id, _, _ string) (models.SetRef, map[string]models.IncludedItem, logging.LogErrorInfo) {
		return set(id)
	}
	getMovieSetByID = func(_ context.Context, id, _, _, _ string) (models.SetRef, map[string]models.IncludedItem, logging.LogErrorInfo) {
		return set(id)
	}
	getMovieCollectionSetByID = func(_ context.Context, id, _, _, _ string, _ bool) (models.SetRef, map[string]models.IncludedItem, logging.LogErrorInfo) {
		return set(id)
	}

	for _, tt := range []struct {
		name       string
		answer     logging.LogErrorInfo
		wasRemoved bool
		want       map[string]bool
	}{
		{"removed", notFound, false, map[string]bool{"7": true}},
		{"still removed", notFound, true, map[string]bool{}},
		{"back again", logging.LogErrorInfo{}, true, map[string]bool{"7": false}},
		{"still there", logging.LogErrorInfo{}, false, map[string]bool{}},
		{"MediUX is down", unavailable, false, map[string]bool{}},
		{"MediUX is down for a removed set", unavailable, true, map[string]bool{}},
	} {
		for _, setType := range []string{"show", "movie", "collection"} {
			t.Run(tt.name+" "+setType, func(t *testing.T) {
				saved, answer = map[string]bool{}, tt.answer
				dbSet := models.DBPosterSetDetail{
					PosterSet:     models.PosterSet{BaseSetInfo: models.BaseSetInfo{ID: "7", Type: setType}},
					SelectedTypes: models.SelectedTypes{Poster: true}, AutoDownload: true, Removed: tt.wasRemoved,
				}
				item := models.MediaItem{TMDB_ID: "1", Title: "Dune", LibraryTitle: "Movies", Type: "movie"}
				if setType == "show" {
					item.Type, item.Series = "show", &models.MediaItemSeries{}
					handleShow(testContext(), item, models.DBSavedItem{MediaItem: item, PosterSets: []models.DBPosterSetDetail{dbSet}})
				} else {
					handleMovie(testContext(), item, models.DBSavedItem{MediaItem: item, PosterSets: []models.DBPosterSetDetail{dbSet}})
				}
				if !maps.Equal(saved, tt.want) {
					t.Errorf("saved = %v, want %v", saved, tt.want)
				}
			})
		}
	}
}

// A collection's other sets are still checked when one is gone
func TestRemovedCollectionSet(t *testing.T) {
	saved := map[string]bool{}
	asked := map[string]int{}
	previousSave, previousGet := setRemovedFromMediux, getCollectionSet
	t.Cleanup(func() { setRemovedFromMediux, getCollectionSet = previousSave, previousGet })
	setRemovedFromMediux = func(_ context.Context, setID string, removed bool) logging.LogErrorInfo {
		saved[setID] = removed
		return logging.LogErrorInfo{}
	}
	getCollectionSet = func(_ context.Context, id string) (mediux.CollectionSet, logging.LogErrorInfo) {
		asked[id]++
		if id == "1" {
			return mediux.CollectionSet{}, logging.LogErrorInfo{Message: "MediUX: Gone", Detail: map[string]any{"status_code": 410}}
		}
		return mediux.CollectionSet{Set: models.BaseSetInfo{ID: id}}, logging.LogErrorInfo{}
	}
	image := func(setID, imageType string) database.SavedCollection {
		return database.SavedCollection{LibraryTitle: "Movies", CollectionTitle: "Dune Collection", ImageType: imageType, SetID: setID, LastDownloaded: time.Now()}
	}
	group := &savedCollection{library: "Movies", title: "Dune Collection", images: []database.SavedCollection{
		image("1", "collection_poster"), image("1", "collection_logo"), image("2", "collection_backdrop"),
	}}
	_, logAction := logging.AddSubActionToContext(testContext(), "Test", logging.LevelInfo)
	queued, problem := checkSavedCollection(testContext(), logAction, group, models.SourceAutoRecheck, false)
	if queued != 0 || !strings.Contains(problem, "Set 1 is no longer on MediUX") {
		t.Errorf("queued = %d, problem = %q", queued, problem)
	}
	if !maps.Equal(saved, map[string]bool{"1": true}) || !maps.Equal(asked, map[string]int{"1": 1, "2": 1}) {
		t.Errorf("saved = %v, asked = %v, want set 1 removed and each set asked for once", saved, asked)
	}
}
