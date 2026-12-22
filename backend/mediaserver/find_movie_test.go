package mediaserver

import (
	"aura/cache"
	"aura/config"
	"aura/logging"
	"aura/models"
	"context"
	"net/http"
	"testing"
)

// replacedMovieServer is a media server where a movie got a new ID, the old one returns a 404
type replacedMovieServer struct {
	MediaServerInterface
	byID   map[string]models.MediaItem
	newest []models.MediaItem
}

func (s replacedMovieServer) GetMediaItemDetails(_ context.Context, item *models.MediaItem) (bool, logging.LogErrorInfo) {
	found, ok := s.byID[item.RatingKey]
	if !ok {
		return false, logging.LogErrorInfo{Message: "not found", Detail: map[string]any{"status_code": http.StatusNotFound}}
	}
	*item = found
	return true, logging.LogErrorInfo{}
}

func (s replacedMovieServer) GetNewestLibrarySectionItems(context.Context, models.LibrarySection, string, string) ([]models.MediaItem, int, int, logging.LogErrorInfo) {
	return append([]models.MediaItem{}, s.newest...), len(s.newest), len(s.newest), logging.LogErrorInfo{}
}

func movieWithFile(ratingKey, edition, path string) models.MediaItem {
	return models.MediaItem{TMDB_ID: "1", Type: "movie", LibraryTitle: "Movies", RatingKey: ratingKey, Edition: edition,
		Movie: &models.MediaItemMovie{File: models.MediaItemFile{Path: path}}}
}

func TestFindMovieWithFile(t *testing.T) {
	previous := newMainMediaServerClient
	t.Cleanup(func() {
		newMainMediaServerClient = previous
		cache.LibraryStore.ClearAllSections()
	})
	isNew := func(item models.MediaItem) bool { return item.Movie.File.Path == "new.mkv" }
	oldItem, sameID, newID := movieWithFile("10", "", "old.mkv"), movieWithFile("10", "", "new.mkv"), movieWithFile("20", "", "new.mkv")
	directors := movieWithFile("30", "Directors Cut", "new.mkv")
	otherMovie := models.MediaItem{TMDB_ID: "2", Type: "movie", LibraryTitle: "Movies", RatingKey: "40"}

	for _, tc := range []struct {
		name       string
		server     replacedMovieServer
		want       string // The rating key found, empty for none
		wantLoaded int
	}{
		{"same ID", replacedMovieServer{byID: map[string]models.MediaItem{"10": sameID}}, "10", 0},
		{"new ID", replacedMovieServer{byID: map[string]models.MediaItem{"20": newID}, newest: []models.MediaItem{otherMovie, newID}}, "20", 0},
		{"not found yet", replacedMovieServer{byID: map[string]models.MediaItem{"10": oldItem}, newest: []models.MediaItem{oldItem}}, "", 1},
		{"an edition aura doesn't have", replacedMovieServer{byID: map[string]models.MediaItem{"30": directors}, newest: []models.MediaItem{directors}}, "", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cache.LibraryStore.ClearAllSections()
			cache.LibraryStore.UpdateSection(movieSection("Movies", oldItem))
			newMainMediaServerClient = func(*config.Config_MediaServer) (MediaServerInterface, logging.LogErrorInfo) {
				return tc.server, logging.LogErrorInfo{}
			}
			movie, found, loaded := FindMovieWithFile(context.Background(), "Movies", "1", isNew)
			if found != (tc.want != "") || movie.RatingKey != tc.want || len(loaded) != tc.wantLoaded {
				t.Errorf("found = %v, movie = %q, loaded = %d, want %q and %d", found, movie.RatingKey, len(loaded), tc.want, tc.wantLoaded)
			}
		})
	}
}

// Another media server's movie with a new ID is found by its TMDB ID
func TestFindMediaItemOnMediaServerWithNewID(t *testing.T) {
	setupOtherMediaServersTest(t)
	newID := movieWithFile("1000", "", "new.mkv")
	newOtherMediaServerClient = func(*config.Config_MediaServer) (MediaServerInterface, logging.LogErrorInfo) {
		return replacedMovieServer{byID: map[string]models.MediaItem{"1000": newID}, newest: []models.MediaItem{newID}}, logging.LogErrorInfo{}
	}
	server := config.Config_MediaServer{ID: "plex2", Name: "Plex 2", Type: "Plex", LibraryMap: map[string]string{"Movies": "Movies"}}
	item, found, Err := FindMediaItemOnMediaServer(context.Background(), server, models.MediaItem{TMDB_ID: "1", Type: "movie", LibraryTitle: "Movies"})
	if Err.Message != "" || !found || item.RatingKey != "1000" {
		t.Fatalf("item = %q, found = %v, error = %q, want 1000", item.RatingKey, found, Err.Message)
	}
	if cached, _ := cache.ServerLibraryStore("plex2").GetMediaItemFromSectionByTMDBIDAndEdition("Movies", "1", ""); cached.RatingKey != "1000" {
		t.Errorf("cached = %q, want the new ID", cached.RatingKey)
	}

	// Without a new item it's still an error
	clearOtherMediaItems()
	newOtherMediaServerClient = func(*config.Config_MediaServer) (MediaServerInterface, logging.LogErrorInfo) {
		return replacedMovieServer{}, logging.LogErrorInfo{}
	}
	if _, found, Err := FindMediaItemOnMediaServer(context.Background(), server, models.MediaItem{TMDB_ID: "1", Type: "movie", LibraryTitle: "Movies"}); found || Err.Message == "" {
		t.Errorf("found = %v, error = %q, want an error", found, Err.Message)
	}
}
