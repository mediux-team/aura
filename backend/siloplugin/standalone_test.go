package siloplugin

import (
	"aura/database"
	"aura/logging"
	"aura/models"
	"context"
	"os"
	"testing"
	"time"
)

// No test reads MediUX's standalone images or aura's database unless it sets them
func TestMain(m *testing.M) {
	getStandaloneAssets = func(context.Context, string, string, map[int]bool) ([]models.StandaloneAsset, logging.LogErrorInfo) {
		return nil, logging.LogErrorInfo{}
	}
	listSavedAssets = func(context.Context, database.SavedAssetsFilter) ([]models.SavedAsset, logging.LogErrorInfo) {
		return nil, logging.LogErrorInfo{}
	}
	os.Exit(m.Run())
}

// useStandalone serves the item's standalone images on MediUX and the saved ones
func useStandalone(t *testing.T, onMediux []models.StandaloneAsset, saved []models.SavedAsset) {
	previousGet, previousList := getStandaloneAssets, listSavedAssets
	t.Cleanup(func() { getStandaloneAssets, listSavedAssets = previousGet, previousList })
	getStandaloneAssets = func(context.Context, string, string, map[int]bool) ([]models.StandaloneAsset, logging.LogErrorInfo) {
		return onMediux, logging.LogErrorInfo{}
	}
	listSavedAssets = func(_ context.Context, filter database.SavedAssetsFilter) ([]models.SavedAsset, logging.LogErrorInfo) {
		if filter.LibraryTitle != "Movies" {
			return nil, logging.LogErrorInfo{}
		}
		return saved, logging.LogErrorInfo{}
	}
}

func TestItemImagesWithStandaloneImages(t *testing.T) {
	useTestSecret(t, "secret")
	useFavorites(t, "creator")
	useDownloadDefaults(t, "poster", "backdrop")
	useMovieSets(t, []models.SetRef{testSet("set", "creator", models.ImageFile{ID: "set-poster", Type: "poster"}, models.ImageFile{ID: "set-backdrop", Type: "backdrop"})}, nil)
	useLibrary(t, models.LibrarySection{LibrarySectionBase: models.LibrarySectionBase{Title: "Movies", Type: "movie"}, MediaItems: []models.MediaItem{
		{TMDB_ID: "1", Type: "movie", Title: "Movie", LibraryTitle: "Movies", RatingKey: "1",
			DBSavedSets: []models.DBSavedSet{{ID: "set", SelectedTypes: models.SelectedTypes{Poster: true, Backdrop: true}}}},
	}})
	standalonePoster := models.StandaloneAsset{ImageFile: models.ImageFile{ID: "alone-poster", Type: "poster", Modified: time.Now()}, Creator: "other"}
	squareArt := models.StandaloneAsset{ImageFile: models.ImageFile{ID: "alone-square", Type: "square_art"}, Creator: "other"}
	useStandalone(t, []models.StandaloneAsset{standalonePoster, squareArt}, []models.SavedAsset{{StandaloneAsset: standalonePoster}})

	// The picker has the sets' images, then the standalone poster. Silo has no square art.
	gallery, Err := ItemImages(testContext(), "1", "movie", PurposeGallery)
	if Err.Message != "" {
		t.Fatal(Err.Message)
	}
	if len(gallery) != 3 || gallery[2].ID != "alone-poster" || gallery[2].SetID != "" || gallery[2].SetTitle != standaloneTitle ||
		gallery[2].SetType != standaloneType || gallery[2].Creator != "other" || !gallery[2].Saved || gallery[2].SetRank != 2 {
		t.Fatalf("gallery = %+v, want the set's poster and backdrop, then the saved standalone poster", gallery)
	}
	token, err := VerifyDownloadToken(testContext(), gallery[2].DownloadPath[len("/api/plugin/silo/download/"):])
	if err != nil || !token.Standalone || token.SetID != "" {
		t.Errorf("token = %+v, %v, want a standalone image's", token, err)
	}

	// A refresh has the saved standalone poster in place of the set's
	refresh, _ := ItemImages(testContext(), "1", "movie", PurposeRefresh)
	if len(refresh) != 2 || refresh[0].ID != "set-backdrop" || refresh[1].ID != "alone-poster" {
		t.Errorf("refresh = %+v, want the set's backdrop and the standalone poster", refresh)
	}
}

func TestQueueAssetForDownload(t *testing.T) {
	useLibrary(t,
		models.LibrarySection{LibrarySectionBase: models.LibrarySectionBase{Title: "Shows", Type: "show"}, MediaItems: []models.MediaItem{{TMDB_ID: "1", Type: "show", Title: "Show", LibraryTitle: "Shows", RatingKey: "1"}}},
		models.LibrarySection{LibrarySectionBase: models.LibrarySectionBase{Title: "4K Shows", Type: "show"}, MediaItems: []models.MediaItem{{TMDB_ID: "1", Type: "show", Title: "Show", LibraryTitle: "4K Shows", RatingKey: "2", IgnoredInDB: true}}},
	)
	queued := []models.DBSavedItem{}
	previousAdd := addToQueue
	t.Cleanup(func() { addToQueue = previousAdd })
	addToQueue = func(_ context.Context, item models.DBSavedItem) logging.LogErrorInfo {
		queued = append(queued, item)
		return logging.LogErrorInfo{}
	}
	two := 2
	titlecard := models.StandaloneAsset{ImageFile: models.ImageFile{ID: "card", Type: "titlecard", SeasonNumber: &two, EpisodeNumber: &two, Title: "Two"}, Creator: "other"}
	var askedSeasons map[int]bool
	useStandalone(t, nil, nil)
	getStandaloneAssets = func(_ context.Context, _, _ string, seasons map[int]bool) ([]models.StandaloneAsset, logging.LogErrorInfo) {
		askedSeasons = seasons
		return []models.StandaloneAsset{titlecard}, logging.LogErrorInfo{}
	}
	token := DownloadToken{TMDB_ID: "1", ItemType: "series", ImageID: "card", ImageType: "titlecard", SeasonNumber: &two, EpisodeNumber: &two, Creator: "other", Standalone: true}

	// Picked in Silo: queued for the library that isn't ignored, with its episode's title
	if n := QueueAssetForDownload(testContext(), token, QueueOptions{AutoDownload: true}); n != 1 || len(queued) != 1 {
		t.Fatalf("queued = %d, %+v, want one job", n, queued)
	}
	job := queued[0]
	if job.MediaItem.LibraryTitle != "Shows" || len(job.PosterSets) != 0 || len(job.Assets) != 1 || job.Source != models.SourceSiloPlugin {
		t.Errorf("job = %+v, want only the standalone titlecard from Silo", job)
	}
	if asset := job.Assets[0]; asset.ID != "card" || asset.Title != "Two" || asset.ItemTMDB_ID != "1" || !asset.AutoDownload {
		t.Errorf("asset = %+v, want the titlecard with Auto Download on", asset)
	}
	if len(askedSeasons) != 1 || !askedSeasons[2] {
		t.Errorf("seasons asked = %v, want only season 2", askedSeasons)
	}

	// On a refresh it's already saved
	token.Refresh = true
	if n := QueueAssetForDownload(testContext(), token, QueueOptions{}); n != 0 || len(queued) != 1 {
		t.Errorf("queued = %d on a refresh, want none", n)
	}
}
