package autodownload

import (
	"aura/config"
	"aura/logging"
	"aura/models"
	"context"
	"maps"
	"testing"
	"time"
)

// setupFileChangeTest sets Apply Images, and which images are already saved in the same place, by ID
func setupFileChangeTest(t *testing.T, applyImages bool, inPlace ...string) {
	t.Helper()
	previousConfig, previousSaved := config.Current, savedInSamePlace
	t.Cleanup(func() { config.Current, savedInSamePlace = previousConfig, previousSaved })
	config.Current.UserPreferences.ApplyImages = applyImages
	config.Current.Images.SaveImagesLocally.Enabled = true
	savedInSamePlace = func(_, _ models.MediaItem, image models.ImageFile) bool {
		for _, id := range inPlace {
			if image.ID == id {
				return true
			}
		}
		return false
	}
}

func queuedReasons(updates []models.DBPosterSetDetail) map[string]string {
	got := map[string]string{}
	for _, update := range updates {
		for _, queued := range update.OnlyImages {
			got[queued.ID] = queued.ReasonTitle
		}
	}
	return got
}

// With Apply Images off, a movie's file change only downloads images that would be saved somewhere else, or that changed on MediUX
func TestHandleMovieFileChange(t *testing.T) {
	old := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	image := func(id, imageType string, modified time.Time) models.ImageFile {
		return models.ImageFile{ID: id, Type: imageType, ItemTMDB_ID: "438631", Modified: modified}
	}
	saved := models.MediaItem{TMDB_ID: "438631", Title: "Dune", LibraryTitle: "Movies", RatingKey: "1", Type: "movie",
		Movie: &models.MediaItemMovie{File: models.MediaItemFile{Path: "/movies/Dune/Dune.mp4", Size: 1 << 30, Duration: 1000}}}
	now := saved
	now.RatingKey = "2"
	now.Movie = &models.MediaItemMovie{File: models.MediaItemFile{Path: "/movies/Dune/Dune.mkv", Size: 2 << 30, Duration: 5000}}
	set := models.DBPosterSetDetail{
		PosterSet:     models.PosterSet{BaseSetInfo: models.BaseSetInfo{ID: "1", Type: "movie"}, Images: []models.ImageFile{image("p", "poster", old), image("b", "backdrop", old)}},
		SelectedTypes: models.SelectedTypes{Poster: true, Backdrop: true},
		AutoDownload:  true,
	}
	set.LastDownloaded = old.AddDate(0, 0, 1)

	tests := []struct {
		name        string
		applyImages bool
		inPlace     []string
		posterDate  time.Time
		setMissing  bool
		want        map[string]string
		skipped     bool // The new file info is saved without a download
	}{
		{"applied again with Apply Images on", true, []string{"p", "b"}, old, false, map[string]string{"p": "Movie Info Changed", "b": "Movie Info Changed"}, false},
		{"already saved", false, []string{"p", "b"}, old, false, map[string]string{}, true},
		{"one is saved somewhere else", false, []string{"p"}, old, false, map[string]string{"b": "Movie Info Changed"}, false},
		{"one was updated on MediUX", false, []string{"p", "b"}, old.AddDate(0, 0, 5), false, map[string]string{"p": "Image Updated"}, false},
		{"the set couldn't be checked", false, []string{"p", "b"}, old, true, map[string]string{}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setupFileChangeTest(t, tt.applyImages, tt.inPlace...)
			previous := getMovieSetByID
			t.Cleanup(func() { getMovieSetByID = previous })
			getMovieSetByID = func(_ context.Context, setID, _, _, _ string) (models.SetRef, map[string]models.IncludedItem, logging.LogErrorInfo) {
				if tt.setMissing {
					return models.SetRef{}, nil, logging.LogErrorInfo{Message: "MediUX is down"}
				}
				return models.SetRef{PosterSet: models.PosterSet{BaseSetInfo: models.BaseSetInfo{ID: setID, Type: "movie"},
					Images: []models.ImageFile{image("p", "poster", tt.posterDate), image("b", "backdrop", old)}}}, nil, logging.LogErrorInfo{}
			}
			result, updates := handleMovie(testContext(), now, models.DBSavedItem{MediaItem: saved, PosterSets: []models.DBPosterSetDetail{set}})
			if got := queuedReasons(updates); !maps.Equal(got, tt.want) {
				t.Errorf("queued = %v, want %v", got, tt.want)
			}
			if skipped := result.fileChangeSkipped && result.OverallResult == "skipped"; skipped != tt.skipped {
				t.Errorf("file info saved = %v, want %v (%+v)", skipped, tt.skipped, result)
			}
		})
	}
}

// With Apply Images off, a show's file changes don't download saved images again, but its new season and episode still do
func TestHandleShowFileChange(t *testing.T) {
	old := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	n := func(v int) *int { return &v }
	card := func(id string, season, episode int) models.ImageFile {
		return models.ImageFile{ID: id, Type: "titlecard", SeasonNumber: n(season), EpisodeNumber: n(episode), ItemTMDB_ID: "95396", Modified: old}
	}
	images := []models.ImageFile{
		{ID: "p", Type: "poster", ItemTMDB_ID: "95396", Modified: old},
		{ID: "s2", Type: "season_poster", SeasonNumber: n(2), ItemTMDB_ID: "95396", Modified: old},
		card("e1", 1, 1), card("e2", 1, 2), card("e3", 1, 3),
	}
	previous := getShowSetByID
	t.Cleanup(func() { getShowSetByID = previous })
	getShowSetByID = func(_ context.Context, setID, _, _ string) (models.SetRef, map[string]models.IncludedItem, logging.LogErrorInfo) {
		return models.SetRef{PosterSet: models.PosterSet{BaseSetInfo: models.BaseSetInfo{ID: setID, Type: "show"}, Images: images}}, nil, logging.LogErrorInfo{}
	}
	episode := func(season, number int, file string) models.MediaItemEpisode {
		return models.MediaItemEpisode{SeasonNumber: season, EpisodeNumber: number, RatingKey: "e", File: models.MediaItemFile{Path: file}}
	}
	show := func(location string, seasons ...models.MediaItemSeason) models.MediaItem {
		return models.MediaItem{TMDB_ID: "95396", Title: "Severance", LibraryTitle: "Series", RatingKey: "1", Type: "show",
			Series: &models.MediaItemSeries{Location: location, Seasons: seasons}}
	}
	seasonOne := func(episodes ...models.MediaItemEpisode) models.MediaItemSeason {
		return models.MediaItemSeason{SeasonNumber: 1, Episodes: episodes}
	}
	saved := show("/tv/Severance", seasonOne(episode(1, 1, "1.mp4"), episode(1, 2, "2.mp4")))
	converted := show("/tv/Severance", seasonOne(episode(1, 1, "1.mkv"), episode(1, 2, "2.mkv")))
	moved := show("/tv2/Severance", seasonOne(episode(1, 1, "1.mp4"), episode(1, 2, "2.mp4"), episode(1, 3, "3.mp4")),
		models.MediaItemSeason{SeasonNumber: 2, Episodes: []models.MediaItemEpisode{episode(2, 1, "4.mp4")}})

	set := models.DBPosterSetDetail{
		PosterSet:     models.PosterSet{BaseSetInfo: models.BaseSetInfo{ID: "1", Type: "show"}, Images: images},
		SelectedTypes: models.SelectedTypes{Poster: true, SeasonPoster: true, Titlecard: true},
		AutoDownload:  true,
	}
	set.LastDownloaded = old.AddDate(0, 0, 1)

	tests := []struct {
		name        string
		applyImages bool
		now         models.MediaItem
		inPlace     []string
		want        map[string]string
	}{
		{"episodes applied again with Apply Images on", true, converted, []string{"p", "e1", "e2"}, map[string]string{"e1": "Episode Changed", "e2": "Episode Changed"}},
		{"episodes already saved", false, converted, []string{"p", "e1", "e2"}, map[string]string{}},
		{"one episode is saved somewhere else", false, converted, []string{"p", "e1"}, map[string]string{"e2": "Episode Changed"}},
		// The new season's poster is in the same place, but it's still a new season
		{"moved with a new season and episode", false, moved, []string{"p", "e1", "e2", "s2"}, map[string]string{"s2": "Season Added", "e3": "Show Info Changed"}},
		{"moved with images next to the show", false, moved, nil, map[string]string{"p": "Show Info Changed", "s2": "Show Info Changed", "e1": "Show Info Changed", "e2": "Show Info Changed", "e3": "Show Info Changed"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setupFileChangeTest(t, tt.applyImages, tt.inPlace...)
			result, updates := handleShow(testContext(), tt.now, models.DBSavedItem{MediaItem: saved, PosterSets: []models.DBPosterSetDetail{set}})
			if got := queuedReasons(updates); !maps.Equal(got, tt.want) {
				t.Errorf("queued = %v, want %v", got, tt.want)
			}
			if saves := result.fileChangeSkipped && result.OverallResult == "skipped"; saves != (len(tt.want) == 0) {
				t.Errorf("file info saved = %v with %v queued", saves, tt.want)
			}
		})
	}
}
