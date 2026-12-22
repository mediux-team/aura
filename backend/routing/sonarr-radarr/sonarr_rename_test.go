package routes_sonarr_radarr

import (
	"aura/logging"
	"aura/models"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"testing"
	"testing/synctest"
	"time"
)

// A rename as Sonarr sends it, without season or episode numbers
const sonarrRename = `{"eventType":"Rename","series":{"title":"Show","path":"/tv/Show","tmdbId":80350},"renamedEpisodeFiles":[
{"id":1,"relativePath":"Season 01/Show - S01E01 - Pilot.mkv","path":"/tv/Show/Season 01/Show - S01E01 - Pilot.mkv","previousRelativePath":"Season 1/a.mkv","previousPath":"/tv/Show/Season 1/a.mkv"},
{"id":2,"relativePath":"Season 01\\Show - Two.mkv","path":"C:\\tv\\Show\\Season 01\\Show - Two.mkv"}]}`

func renamePayload(t *testing.T) SonarrWebHookOnUpgradePayload {
	t.Helper()
	var payload SonarrWebHookOnUpgradePayload
	if err := json.Unmarshal([]byte(sonarrRename), &payload); err != nil {
		t.Fatal(err)
	}
	if payload.kind() != "Rename" || len(payload.RenamedFiles) != 2 {
		t.Fatalf("payload = %+v, want a rename of 2 files", payload)
	}
	return payload
}

// showWithFiles is a show with season 1's files, the first one is episode 1
func showWithFiles(paths ...string) *models.MediaItemSeries {
	season := models.MediaItemSeason{SeasonNumber: 1}
	for i, path := range paths {
		season.Episodes = append(season.Episodes, models.MediaItemEpisode{SeasonNumber: 1, EpisodeNumber: i + 1, File: models.MediaItemFile{Path: path}})
	}
	return &models.MediaItemSeries{Seasons: []models.MediaItemSeason{season}}
}

func TestMatchRenamedFiles(t *testing.T) {
	files := renamePayload(t).RenamedFiles
	for _, tc := range []struct {
		name    string
		paths   []string
		want    []SonarrEpisode
		missing int
	}{
		{"another mount", []string{"/data/Show/Season 01/Show - S01E01 - Pilot.mkv", "/data/Show/Season 01/Show - Two.mkv"}, []SonarrEpisode{{1, 1}, {2, 1}}, 0},
		{"two episodes in one file", []string{"/data/Show/Season 01/Show - Two.mkv", "/data/Show/Season 01/Show - Two.mkv"}, []SonarrEpisode{{1, 1}, {2, 1}}, 1},
		{"the old folder", []string{"/data/Show/Season 1/Show - S01E01 - Pilot.mkv", "/data/Show/Season 1/Show - Two.mkv"}, nil, 2},
		{"only the end of a name", []string{"/data/Show/My Season 01/Show - Two.mkv"}, nil, 2},
	} {
		got, missing := matchRenamedFiles(models.MediaItem{Series: showWithFiles(tc.paths...)}, files)
		if !slices.Equal(got, tc.want) || len(missing) != tc.missing {
			t.Errorf("%s: episodes = %v with %d missing, want %v with %d", tc.name, got, len(missing), tc.want, tc.missing)
		}
	}
}

func TestFileNameEpisodes(t *testing.T) {
	for name, want := range map[string][]SonarrEpisode{
		"Season 01/Show - S01E02 - Title.mkv":  {{2, 1}},
		"Season 01/show.s01e02e03.1080p.mkv":   {{2, 1}, {3, 1}},
		"Season 01/Show_S01E02-E03.mkv":        {{2, 1}, {3, 1}},
		"Season 01/Show S01E02.S01E03.mkv":     {{2, 1}, {3, 1}},
		"Specials/Show - S00E10.mkv":           {{10, 0}},
		"S01E01/Show - 2024-05-01 - Title.mkv": nil,
		"Season 01/Show - 012 - Title.mkv":     nil,
	} {
		if got := fileNameEpisodes(SonarrFile{RelativePath: name}); !slices.Equal(got, want) {
			t.Errorf("%s: episodes = %v, want %v", name, got, want)
		}
	}
}

func TestGetSonarrShowRenamed(t *testing.T) {
	// The log file's goroutine must start outside synctest
	_, ld := logging.CreateLoggingContext(context.Background(), "test")
	ld.Log()
	files := renamePayload(t).RenamedFiles

	// How long it takes and what's found when the server has the new names from the given try, 0 for never
	run := func(t *testing.T, foundFrom int) (episodes []SonarrEpisode, waited time.Duration) {
		tries := 0
		previous := getShowDetails
		t.Cleanup(func() { getShowDetails = previous })
		getShowDetails = func(_ context.Context, item *models.MediaItem) (bool, logging.LogErrorInfo) {
			tries++
			item.Series = showWithFiles("/data/Show/Season 1/a.mkv", "/data/Show/Season 1/b.mkv")
			if foundFrom > 0 && tries >= foundFrom {
				item.Series = showWithFiles("/data/Show/Season 01/Show - S01E01 - Pilot.mkv", "/data/Show/Season 01/Show - Two.mkv")
			}
			return true, logging.LogErrorInfo{}
		}
		start := time.Now()
		item := sonarrShow("Series").MediaItem
		missing, ok := getSonarrShow(testContext(), &item, files)
		if !ok {
			t.Fatal("the show wasn't found")
		}
		return renamedEpisodes(testContext(), item, files, missing), time.Since(start)
	}
	for _, tc := range []struct {
		name      string
		foundFrom int
		want      []SonarrEpisode
		waited    time.Duration
	}{
		{"already scanned", 1, []SonarrEpisode{{1, 1}, {2, 1}}, 0},
		{"scanned after 20 seconds", 3, []SonarrEpisode{{1, 1}, {2, 1}}, 20 * time.Second},
		{"never scanned uses the names", 0, []SonarrEpisode{{1, 1}}, 50 * time.Second},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				if got, waited := run(t, tc.foundFrom); !slices.Equal(got, tc.want) || waited != tc.waited {
					t.Errorf("episodes = %v after %s, want %v after %s", got, waited, tc.want, tc.waited)
				}
			})
		})
	}
}

// Renames of a show are handled together, apart from its imports
func TestSonarrBatchRename(t *testing.T) {
	_, ld := logging.CreateLoggingContext(context.Background(), "test")
	ld.Log()
	rename := renamePayload(t)
	synctest.Test(t, func(t *testing.T) {
		runs := recordSonarrRuns(t)
		batchSonarrWebhook(testContext(), rename, sonarrShow("Series"), nil)
		batchSonarrWebhook(testContext(), rename, sonarrShow("Series"), nil)
		batchSonarrWebhook(testContext(), sonarrEpisode(1, 1, false), sonarrShow("Series"), nil)
		time.Sleep(time.Minute)
		if len(runs) != 2 {
			t.Fatalf("runs = %d, want the renames and the import", len(runs))
		}
		got := []string{}
		for range 2 {
			run := <-runs
			got = append(got, fmt.Sprintf("%s %d %d", run.payload.kind(), len(run.payload.RenamedFiles), len(run.payload.Episodes)))
		}
		slices.Sort(got)
		if want := []string{"Download 0 1", "Rename 4 0"}; !slices.Equal(got, want) {
			t.Errorf("runs = %v, want %v", got, want)
		}
	})
}
