package routes_sonarr_radarr

import (
	"aura/config"
	"aura/database"
	"aura/logging"
	"aura/models"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

// Events as Radarr sends them
const (
	radarrUpgrade = `{"eventType":"Download","isUpgrade":true,"movie":{"id":1,"title":"Dune","year":2021,"folderPath":"/movies/Dune (2021)","tmdbId":438631},
"movieFile":{"id":2,"relativePath":"Dune (2021) 2160p.mkv","path":"/movies/Dune (2021)/Dune (2021) 2160p.mkv"},"deletedFiles":[{"id":1,"relativePath":"Dune (2021) 1080p.mkv"}]}`
	radarrRename = `{"eventType":"Rename","movie":{"id":1,"title":"Dune","tmdbId":438631},
"renamedMovieFiles":[{"id":2,"relativePath":"Dune.mkv","path":"/movies/Dune (2021)/Dune.mkv","previousRelativePath":"Dune (2021) 2160p.mkv"}]}`
)

func radarrPayload(t *testing.T, body string) (payload RadarrWebhookPayload) {
	t.Helper()
	if err := json.Unmarshal([]byte(body), &payload); err != nil {
		t.Fatal(err)
	}
	return payload
}

func radarrMovie(edition, path string) models.MediaItem {
	return models.MediaItem{TMDB_ID: "438631", LibraryTitle: "Movies", Title: "Dune", Year: 2021, Type: "movie", RatingKey: "1" + edition, Edition: edition,
		Movie: &models.MediaItemMovie{File: models.MediaItemFile{Path: path}}}
}

func radarrSet(id string, types models.SelectedTypes) models.DBPosterSetDetail {
	return models.DBPosterSetDetail{
		PosterSet:     models.PosterSet{BaseSetInfo: models.BaseSetInfo{ID: id, Type: "movie", Title: "Set " + id, Creator: "creator"}},
		SelectedTypes: types,
	}
}

func TestIsSameFile(t *testing.T) {
	file := SonarrFile{RelativePath: "Dune.mkv", Path: "/movies/Dune (2021)/Dune.mkv"}
	for path, want := range map[string]bool{
		"/data/Dune (2021)/Dune.mkv":     true,
		`D:\Movies\Dune (2021)\Dune.mkv`: true,
		"/data/Dune (2021)/Old Dune.mkv": false,
		"":                               false,
	} {
		if got := isSameFile(path, file); got != want {
			t.Errorf("isSameFile(%q) = %v, want %v", path, got, want)
		}
	}
	if isSameFile("/data/Dune.mkv", SonarrFile{}) {
		t.Error("a file without a path matched")
	}
	if !isSameFile("/data/Dune.mkv", SonarrFile{Path: `C:\Movies\Dune.mkv`}) {
		t.Error("a file with only its full path didn't match")
	}
}

func TestProcessRadarrEvent(t *testing.T) {
	// The log file's goroutine must start outside synctest
	_, ld := logging.CreateLoggingContext(context.Background(), "test")
	ld.Log()

	previousFind, previousSet, previousAdd := findMovieWithFile, getLatestMovieSet, addRadarrJob
	t.Cleanup(func() { findMovieWithFile, getLatestMovieSet, addRadarrJob = previousFind, previousSet, previousAdd })
	getLatestMovieSet = func(_ context.Context, setID, _ string, _ models.MediaItem) (models.PosterSet, logging.LogErrorInfo) {
		if setID == "broken" {
			return models.PosterSet{}, logging.LogErrorInfo{Message: "MediUX is down"}
		}
		return models.PosterSet{BaseSetInfo: models.BaseSetInfo{ID: setID, Type: "movie"}, Images: []models.ImageFile{
			{ID: "poster-" + setID, Type: "poster", ItemTMDB_ID: "438631"},
			{ID: "backdrop-" + setID, Type: "backdrop", ItemTMDB_ID: "438631"},
			{ID: "other-" + setID, Type: "poster", ItemTMDB_ID: "693134"},
		}}, logging.LogErrorInfo{}
	}

	posters := models.SelectedTypes{Poster: true}
	saved := map[string]savedMovieEdition{
		"": {sets: []models.DBPosterSetDetail{radarrSet("100", posters), radarrSet("broken", posters)},
			assets: []models.SavedAsset{{StandaloneAsset: models.StandaloneAsset{ImageFile: models.ImageFile{ID: "logo", Type: "logo"}}, AutoDownload: true}}},
		"IMAX": {sets: []models.DBPosterSetDetail{radarrSet("200", posters)}},
	}
	const newFile, oldFile = "/data/Dune (2021)/Dune (2021) 2160p.mkv", "/data/Dune (2021)/Dune (2021) 1080p.mkv"

	for _, tc := range []struct {
		name       string
		body       string
		foundAfter int // The try the media server has the new file on
		movies     []models.MediaItem
		wantSet    string // Empty for no job
		wantReason string
		wantWait   time.Duration
	}{
		{"found straight away", radarrUpgrade, 1, []models.MediaItem{radarrMovie("", newFile)}, "100", "Upgrade", 10 * time.Second},
		{"found on the third try", radarrUpgrade, 3, []models.MediaItem{radarrMovie("", newFile)}, "100", "Upgrade", 30 * time.Second},
		{"only the edition with the file", radarrUpgrade, 1, []models.MediaItem{radarrMovie("", oldFile), radarrMovie("IMAX", newFile)}, "200", "Upgrade", 10 * time.Second},
		{"renamed", radarrRename, 1, []models.MediaItem{radarrMovie("", "/data/Dune (2021)/Dune.mkv")}, "100", "Rename", 10 * time.Second},
		{"never found, one edition", radarrUpgrade, 99, []models.MediaItem{radarrMovie("", oldFile)}, "100", "Upgrade", time.Minute},
		{"never found, two editions", radarrUpgrade, 99, []models.MediaItem{radarrMovie("", oldFile), radarrMovie("IMAX", oldFile)}, "", "", time.Minute},
		{"an edition that isn't saved", radarrUpgrade, 1, []models.MediaItem{radarrMovie("Extended", newFile)}, "", "", time.Minute},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				tries := 0
				findMovieWithFile = func(_ context.Context, _, _ string, hasFile func(models.MediaItem) bool) (models.MediaItem, bool, []models.MediaItem) {
					tries++
					for _, movie := range tc.movies {
						if tries >= tc.foundAfter && hasFile(movie) {
							return movie, true, nil
						}
					}
					return models.MediaItem{}, false, append([]models.MediaItem{}, tc.movies...)
				}
				jobs := []models.DBSavedItem{}
				addRadarrJob = func(_ context.Context, job models.DBSavedItem) logging.LogErrorInfo {
					jobs = append(jobs, job)
					return logging.LogErrorInfo{}
				}

				start := time.Now()
				processRadarrEvent(testContext(), radarrPayload(t, tc.body), "Movies", saved)
				if waited := time.Since(start); waited != tc.wantWait {
					t.Errorf("waited %s, want %s", waited, tc.wantWait)
				}
				if tc.wantSet == "" {
					if len(jobs) != 0 {
						t.Fatalf("jobs = %+v, want none", jobs)
					}
					return
				}
				if len(jobs) != 1 || jobs[0].Source != models.SourceRadarrWebhook || len(jobs[0].PosterSets) != 1 {
					t.Fatalf("jobs = %+v, want one with one set", jobs)
				}
				set := jobs[0].PosterSets[0]
				if set.ID != tc.wantSet || len(set.OnlyImages) != 1 || set.OnlyImages[0].ID != "poster-"+tc.wantSet || set.OnlyImages[0].ReasonTitle != tc.wantReason {
					t.Errorf("set %s with %+v, want the poster of set %s for %s", set.ID, set.OnlyImages, tc.wantSet, tc.wantReason)
				}
				if want := len(saved[jobs[0].MediaItem.Edition].assets); len(jobs[0].Assets) != want {
					t.Errorf("standalone images = %d, want %d", len(jobs[0].Assets), want)
				}
			})
		})
	}
}

func TestRadarrWebhookHandler(t *testing.T) {
	t.Setenv(config.DatabasePathEnv, "")
	previousPath, previousClient, previousProcess := config.ConfigPath, database.Client, processRadarrWebhook
	config.ConfigPath = t.TempDir()
	ctx := testContext()
	t.Cleanup(func() {
		_ = database.Close(ctx)
		config.ConfigPath, database.Client, processRadarrWebhook = previousPath, previousClient, previousProcess
	})
	if _, Err := database.Init(ctx); Err.Message != "" {
		t.Fatal(Err.Message)
	}
	// Two editions with a set, and one with no types selected
	for edition, types := range map[string]models.SelectedTypes{"": {Poster: true}, "IMAX": {Backdrop: true}, "Extended": {}} {
		item := models.DBSavedItem{MediaItem: radarrMovie(edition, "/data/old.mkv"), PosterSets: []models.DBPosterSetDetail{radarrSet("100"+edition, types)}}
		if Err := database.UpsertSavedItem(ctx, item); Err.Message != "" {
			t.Fatal(Err.Message)
		}
	}

	runs := make(chan map[string]savedMovieEdition, 10)
	processRadarrWebhook = func(_ context.Context, _ RadarrWebhookPayload, _ string, saved map[string]savedMovieEdition) {
		runs <- saved
	}
	send := func(url, body string) int {
		w := httptest.NewRecorder()
		RadarrWebhookHandler(w, httptest.NewRequest(http.MethodPost, url, strings.NewReader(body)))
		return w.Code
	}
	const url = "/api/radarr/webhook?library=Movies"

	for _, body := range []string{radarrUpgrade, radarrRename} {
		if code := send(url, body); code != http.StatusOK {
			t.Fatalf("status = %d", code)
		}
		select {
		case saved := <-runs:
			if len(saved) != 2 || len(saved[""].sets) != 1 || len(saved["IMAX"].sets) != 1 {
				t.Errorf("saved = %+v, want the two editions with types selected", saved)
			}
		case <-time.After(10 * time.Second):
			t.Fatal("the webhook was never handled")
		}
	}

	// These are answered, with nothing to do
	for _, tc := range []struct{ url, body string }{
		{url, `{"eventType":"Test","movie":{"title":"Test Title","tmdbId":1}}`},
		{url, `{"eventType":"Download","movie":{"title":"Dune","tmdbId":438631}}`},
		{url, strings.Replace(radarrUpgrade, "438631", "5", 1)},
		{"/api/radarr/webhook?library=Other", radarrUpgrade},
	} {
		if code := send(tc.url, tc.body); code != http.StatusOK {
			t.Errorf("status = %d for %s", code, tc.body)
		}
	}
	if code := send("/api/radarr/webhook", radarrUpgrade); code == http.StatusOK {
		t.Error("a webhook without a library was accepted")
	}
	if code := send(url, "{"); code != http.StatusBadRequest {
		t.Errorf("status = %d for a broken payload, want 400", code)
	}
	time.Sleep(100 * time.Millisecond)
	if len(runs) != 0 {
		t.Errorf("%d more runs, want none", len(runs))
	}
}
