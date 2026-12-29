package autodownload

import (
	"aura/database"
	"aura/logging"
	"aura/models"
	"context"
	"fmt"
	"maps"
	"slices"
	"testing"
	"time"
)

func testShow(episodes ...EpisodeRef) models.MediaItem {
	item := models.MediaItem{TMDB_ID: "95396", Title: "Severance", LibraryTitle: "Series", RatingKey: "1", Type: "show", Series: &models.MediaItemSeries{}}
	for _, ref := range episodes {
		episode := models.MediaItemEpisode{SeasonNumber: ref.SeasonNumber, EpisodeNumber: ref.EpisodeNumber}
		i := slices.IndexFunc(item.Series.Seasons, func(s models.MediaItemSeason) bool { return s.SeasonNumber == ref.SeasonNumber })
		if i == -1 {
			item.Series.Seasons = append(item.Series.Seasons, models.MediaItemSeason{SeasonNumber: ref.SeasonNumber})
			i = len(item.Series.Seasons) - 1
		}
		item.Series.Seasons[i].Episodes = append(item.Series.Seasons[i].Episodes, episode)
	}
	return item
}

func testSpotImage(imageType string, season, episode int) models.ImageFile {
	image := models.ImageFile{ID: fmt.Sprintf("%s-%d-%d", imageType, season, episode), Type: imageType, SeasonNumber: &season, ItemTMDB_ID: "95396",
		Modified: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)}
	if imageType == "titlecard" {
		image.EpisodeNumber = &episode
	}
	return image
}

// A new episode is saved only when no saved set or standalone image has an image for it
func TestSaveNewEpisodes(t *testing.T) {
	previousList, previousAdd := listSavedAssets, addMediaItemEpisodes
	t.Cleanup(func() { listSavedAssets, addMediaItemEpisodes = previousList, previousAdd })

	cards, all := models.SelectedTypes{Titlecard: true}, models.SelectedTypes{SeasonPoster: true, Titlecard: true}
	saved := testShow(EpisodeRef{1, 1})
	newEpisode := testShow(EpisodeRef{1, 1}, EpisodeRef{1, 2})
	newSeason := testShow(EpisodeRef{1, 1}, EpisodeRef{2, 1}, EpisodeRef{2, 2})

	tests := []struct {
		name       string
		now        models.MediaItem
		selected   models.SelectedTypes
		images     []models.ImageFile
		standalone []models.ImageFile
		want       []string
	}{
		{"nothing new", saved, all, nil, nil, nil},
		{"new episode", newEpisode, all, []models.ImageFile{testSpotImage("titlecard", 1, 1)}, nil, []string{"1x2"}},
		{"new season", newSeason, all, nil, nil, []string{"2x1", "2x2"}},
		{"the set has its titlecard", newEpisode, all, []models.ImageFile{testSpotImage("titlecard", 1, 2)}, nil, nil},
		{"the set's titlecards aren't selected", newEpisode, models.SelectedTypes{Poster: true}, []models.ImageFile{testSpotImage("titlecard", 1, 2)}, nil, []string{"1x2"}},
		{"a standalone titlecard", newEpisode, all, nil, []models.ImageFile{testSpotImage("titlecard", 1, 2)}, nil},
		{"one of the new season's titlecards", newSeason, all, []models.ImageFile{testSpotImage("titlecard", 2, 1)}, nil, []string{"2x2"}},
		{"the new season's poster", newSeason, all, []models.ImageFile{testSpotImage("season_poster", 2, 0)}, nil, nil},
		{"the new season's poster isn't selected", newSeason, cards, []models.ImageFile{testSpotImage("season_poster", 2, 0)}, nil, []string{"2x1", "2x2"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			listSavedAssets = func(context.Context, database.SavedAssetsFilter) (assets []models.SavedAsset, Err logging.LogErrorInfo) {
				for _, image := range tt.standalone {
					assets = append(assets, models.SavedAsset{StandaloneAsset: models.StandaloneAsset{ImageFile: image}})
				}
				return assets, Err
			}
			var got []string
			addMediaItemEpisodes = func(_ context.Context, item models.MediaItem) logging.LogErrorInfo {
				for _, season := range item.Series.Seasons {
					for _, episode := range season.Episodes {
						got = append(got, fmt.Sprintf("%dx%d", season.SeasonNumber, episode.EpisodeNumber))
					}
				}
				return logging.LogErrorInfo{}
			}
			set := models.DBPosterSetDetail{PosterSet: models.PosterSet{Images: tt.images}, SelectedTypes: tt.selected}
			episodes := len(tt.now.Series.Seasons)
			saveNewEpisodes(testContext(), tt.now, models.DBSavedItem{MediaItem: saved, PosterSets: []models.DBPosterSetDetail{set}})
			if !slices.Equal(got, tt.want) {
				t.Errorf("saved = %v, want %v", got, tt.want)
			}
			if len(tt.now.Series.Seasons) != episodes {
				t.Error("the item's own seasons were changed")
			}
		})
	}
}

// A titlecard uploaded after its episode was saved still downloads
func TestHandleShowTitlecardAfterEpisodeSaved(t *testing.T) {
	previous := getShowSetByID
	t.Cleanup(func() { getShowSetByID = previous })
	first, late := testSpotImage("titlecard", 1, 1), testSpotImage("titlecard", 1, 2)
	getShowSetByID = func(_ context.Context, setID, _, _ string) (models.SetRef, map[string]models.IncludedItem, logging.LogErrorInfo) {
		return models.SetRef{PosterSet: models.PosterSet{BaseSetInfo: models.BaseSetInfo{ID: setID, Type: "show"}, Images: []models.ImageFile{first, late}}}, nil, logging.LogErrorInfo{}
	}
	set := models.DBPosterSetDetail{
		PosterSet:     models.PosterSet{BaseSetInfo: models.BaseSetInfo{ID: "1", Type: "show"}, Images: []models.ImageFile{first}},
		SelectedTypes: models.SelectedTypes{Titlecard: true},
		AutoDownload:  true,
	}
	set.LastDownloaded = late.Modified.AddDate(0, 0, 10) // The set was downloaded after the titlecard's date
	item := testShow(EpisodeRef{1, 1}, EpisodeRef{1, 2})
	setupFileChangeTest(t, true)
	_, updates := handleShow(testContext(), item, models.DBSavedItem{MediaItem: item, PosterSets: []models.DBPosterSetDetail{set}})
	if got, want := queuedReasons(updates), map[string]string{late.ID: "New Image in Set"}; !maps.Equal(got, want) {
		t.Errorf("queued = %v, want %v", got, want)
	}
}
