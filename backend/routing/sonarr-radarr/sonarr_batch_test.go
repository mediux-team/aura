package routes_sonarr_radarr

import (
	"aura/config"
	"aura/database"
	"aura/logging"
	"aura/models"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

type sonarrRun struct {
	payload SonarrWebHookOnUpgradePayload
	dbItem  models.DBSavedItem
	at      time.Duration
}

// recordSonarrRuns records the batches instead of handling them
func recordSonarrRuns(t *testing.T) chan sonarrRun {
	t.Helper()
	runs := make(chan sonarrRun, 10)
	start := time.Now()
	previous := processSonarrBatch
	processSonarrBatch = func(_ context.Context, payload SonarrWebHookOnUpgradePayload, dbItem models.DBSavedItem, _ []models.SavedAsset) {
		runs <- sonarrRun{payload, dbItem, time.Since(start)}
	}
	t.Cleanup(func() { processSonarrBatch = previous })
	return runs
}

func sonarrShow(library string) models.DBSavedItem {
	return models.DBSavedItem{MediaItem: models.MediaItem{TMDB_ID: "80350", LibraryTitle: library, Title: "Show", Type: "show"}}
}

func sonarrEpisode(season, episode int, upgrade bool) SonarrWebHookOnUpgradePayload {
	return SonarrWebHookOnUpgradePayload{IsUpgrade: upgrade, Episodes: []SonarrEpisode{{SeasonNumber: season, EpisodeNumber: episode}}}
}

func TestSonarrBatch(t *testing.T) {
	// The log file's goroutine must start outside synctest
	_, ld := logging.CreateLoggingContext(context.Background(), "test")
	ld.Log()

	t.Run("a season's webhooks are handled together", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			runs := recordSonarrRuns(t)
			for episode := 1; episode <= 22; episode++ {
				batchSonarrWebhook(testContext(), sonarrEpisode(4, episode, false), sonarrShow("Series"), nil)
				time.Sleep(400 * time.Millisecond)
			}
			time.Sleep(time.Minute)
			if len(runs) != 1 {
				t.Fatalf("runs = %d, want 1", len(runs))
			}
			run := <-runs
			if len(run.payload.Episodes) != 22 {
				t.Errorf("episodes = %d, want 22", len(run.payload.Episodes))
			}

			// The new season's poster once, and each episode's titlecard
			season := 4
			images := []models.ImageFile{{ID: "s4", Type: "season_poster", SeasonNumber: &season}}
			for episode := 1; episode <= 22; episode++ {
				images = append(images, models.ImageFile{ID: fmt.Sprintf("e%d", episode), Type: "titlecard", SeasonNumber: &season, EpisodeNumber: &episode})
			}
			set := models.DBPosterSetDetail{SelectedTypes: models.SelectedTypes{SeasonPoster: true, Titlecard: true}}
			if got := sonarrImages(testContext(), run.payload, run.dbItem.MediaItem, set, images); len(got) != 23 {
				t.Errorf("images = %d, want 23", len(got))
			}
		})
	})

	t.Run("one episode waits 10 seconds", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			runs := recordSonarrRuns(t)
			batchSonarrWebhook(testContext(), sonarrEpisode(4, 1, false), sonarrShow("Series"), nil)
			if run := <-runs; run.at != sonarrBatchDelay {
				t.Errorf("ran after %s, want %s", run.at, sonarrBatchDelay)
			}
		})
	})

	t.Run("upgrades and other libraries are separate", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			runs := recordSonarrRuns(t)
			batchSonarrWebhook(testContext(), sonarrEpisode(4, 1, false), sonarrShow("Series"), nil)
			batchSonarrWebhook(testContext(), sonarrEpisode(3, 1, true), sonarrShow("Series"), nil)
			batchSonarrWebhook(testContext(), sonarrEpisode(4, 1, false), sonarrShow("4K Series"), nil)
			time.Sleep(time.Minute)
			if len(runs) != 3 {
				t.Fatalf("runs = %d, want 3", len(runs))
			}
			for range 3 {
				run := <-runs
				if len(run.payload.Episodes) != 1 || run.payload.IsUpgrade != (run.payload.Episodes[0].SeasonNumber == 3) {
					t.Errorf("run = %+v, want only its own episode", run.payload)
				}
			}
		})
	})

	t.Run("a long import doesn't wait forever", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			runs := recordSonarrRuns(t)
			const webhooks = 20
			for episode := 1; episode <= webhooks; episode++ {
				batchSonarrWebhook(testContext(), sonarrEpisode(4, episode, false), sonarrShow("Series"), nil)
				time.Sleep(7 * time.Second)
			}
			time.Sleep(time.Minute)
			synctest.Wait()
			first, episodes := true, 0
			for len(runs) > 0 {
				run := <-runs
				if first && run.at != sonarrBatchMaxWait {
					t.Errorf("first run after %s, want %s", run.at, sonarrBatchMaxWait)
				}
				first = false
				episodes += len(run.payload.Episodes)
			}
			if episodes != webhooks {
				t.Errorf("episodes = %d, want each of the %d once", episodes, webhooks)
			}
		})
	})
}

// A webhook for each episode of a new season is handled as one download, and a rename on its own
func TestSonarrWebhookHandler(t *testing.T) {
	t.Setenv(config.DatabasePathEnv, "")
	previousPath, previousClient, previousDelay := config.ConfigPath, database.Client, sonarrBatchDelay
	config.ConfigPath = t.TempDir()
	sonarrBatchDelay = 200 * time.Millisecond
	ctx := testContext()
	t.Cleanup(func() {
		_ = database.Close(ctx)
		config.ConfigPath, database.Client, sonarrBatchDelay = previousPath, previousClient, previousDelay
	})
	if _, Err := database.Init(ctx); Err.Message != "" {
		t.Fatal(Err.Message)
	}
	saved := sonarrShow("Series")
	saved.MediaItem.RatingKey, saved.MediaItem.Year = "1", 2018
	saved.MediaItem.Series = &models.MediaItemSeries{Seasons: []models.MediaItemSeason{{SeasonNumber: 1, RatingKey: "11"}}}
	saved.PosterSets = []models.DBPosterSetDetail{{
		PosterSet:     models.PosterSet{BaseSetInfo: models.BaseSetInfo{ID: "100", Type: "show", Title: "Set", Creator: "creator"}},
		SelectedTypes: models.SelectedTypes{SeasonPoster: true, Titlecard: true},
	}}
	if Err := database.UpsertSavedItem(ctx, saved); Err.Message != "" {
		t.Fatal(Err.Message)
	}

	runs := recordSonarrRuns(t)
	for episode := 1; episode <= 22; episode++ {
		body := fmt.Sprintf(`{"eventType":"Download","series":{"title":"Show","tmdbId":80350},"episodes":[{"seasonNumber":4,"episodeNumber":%d}]}`, episode)
		w := httptest.NewRecorder()
		SonarrWebhookHandler(w, httptest.NewRequest(http.MethodPost, "/api/sonarr/webhook?library=Series", strings.NewReader(body)))
		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, %s", w.Code, w.Body)
		}
	}
	select {
	case run := <-runs:
		if len(run.payload.Episodes) != 22 || len(run.dbItem.PosterSets) != 1 {
			t.Errorf("run has %d episodes and %d sets, want 22 and 1", len(run.payload.Episodes), len(run.dbItem.PosterSets))
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the webhooks were never handled")
	}
	time.Sleep(2 * sonarrBatchDelay)
	if len(runs) != 0 {
		t.Errorf("%d more runs, want one for the season", len(runs))
	}

	// A rename is handled too, and one without files or another event isn't
	for _, body := range []string{sonarrRename, `{"eventType":"Rename","series":{"title":"Show","tmdbId":80350}}`, `{"eventType":"Test","series":{"title":"Show","tmdbId":80350}}`} {
		w := httptest.NewRecorder()
		SonarrWebhookHandler(w, httptest.NewRequest(http.MethodPost, "/api/sonarr/webhook?library=Series", strings.NewReader(body)))
		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, %s", w.Code, w.Body)
		}
	}
	time.Sleep(3 * sonarrBatchDelay)
	if len(runs) != 1 {
		t.Fatalf("runs = %d, want only the rename", len(runs))
	}
	if run := <-runs; run.payload.kind() != "Rename" || len(run.payload.RenamedFiles) != 2 {
		t.Errorf("run = %+v, want the rename of 2 files", run.payload)
	}
}
