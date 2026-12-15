package autodownload

import (
	"aura/logging"
	"aura/models"
	"context"
	"testing"
	"time"
)

// A season added since the last download gets its poster and backdrop, specials too
func TestHandleShowAppliesANewSeasonsBackdrop(t *testing.T) {
	old := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	n := func(v int) *int { return &v }
	image := func(id, imageType string, season int) models.ImageFile {
		return models.ImageFile{ID: id, Type: imageType, SeasonNumber: n(season), ItemTMDB_ID: "95396", Modified: old}
	}
	images := []models.ImageFile{
		image("s1", "season_poster", 1), image("sb1", "season_backdrop", 1),
		image("s2", "season_poster", 2), image("sb2", "season_backdrop", 2),
		image("s0", "season_poster", 0), image("sb0", "season_backdrop", 0),
	}
	previous := getShowSetByID
	t.Cleanup(func() { getShowSetByID = previous })
	getShowSetByID = func(ctx context.Context, setID, library, edition string) (models.SetRef, map[string]models.IncludedItem, logging.LogErrorInfo) {
		return models.SetRef{PosterSet: models.PosterSet{BaseSetInfo: models.BaseSetInfo{ID: setID, Type: "show"}, Images: images}}, nil, logging.LogErrorInfo{}
	}

	season := func(number int) models.MediaItemSeason {
		return models.MediaItemSeason{SeasonNumber: number, RatingKey: "season", Episodes: []models.MediaItemEpisode{{SeasonNumber: number, EpisodeNumber: 1, RatingKey: "episode"}}}
	}
	saved := models.MediaItem{TMDB_ID: "95396", Title: "Severance", LibraryTitle: "Series", RatingKey: "1", Type: "show",
		Series: &models.MediaItemSeries{Location: "/tv/Severance", Seasons: []models.MediaItemSeason{season(1)}}}
	now := saved
	now.Series = &models.MediaItemSeries{Location: "/tv/Severance", Seasons: []models.MediaItemSeason{season(0), season(1), season(2)}}

	set := models.DBPosterSetDetail{
		PosterSet:     models.PosterSet{BaseSetInfo: models.BaseSetInfo{ID: "1", Type: "show"}, Images: images},
		SelectedTypes: models.SelectedTypes{SeasonPoster: true, SeasonBackdrop: true},
		AutoDownload:  true,
	}
	set.LastDownloaded = old.AddDate(0, 0, 1)
	_, updates := handleShow(testContext(), now, models.DBSavedItem{MediaItem: saved, PosterSets: []models.DBPosterSetDetail{set}})
	got := map[string]string{}
	for _, update := range updates {
		for _, queued := range update.OnlyImages {
			got[queued.ID] = queued.ReasonTitle
		}
	}
	for _, id := range []string{"s2", "sb2", "s0", "sb0"} {
		if got[id] != "Season Added" {
			t.Errorf("%s = %q, want Season Added (queued %v)", id, got[id], got)
		}
	}
	if _, queued := got["sb1"]; queued || len(got) != 4 {
		t.Errorf("queued = %v, want only the new seasons' images", got)
	}
}
