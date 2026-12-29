package downloadqueue

import (
	"aura/config"
	"aura/database"
	"aura/logging"
	"aura/models"
	"aura/utils"
	"context"
	"testing"
)

type sentSummary struct {
	source string
	vars   map[string]string
	utils.AutoDownloadSummary
}

// useAutoRuns starts without runs, and returns the summaries sent
func useAutoRuns(t *testing.T) *[]sentSummary {
	t.Helper()
	previousRuns, previousEnqueue, previousSend := autoRuns, enqueueDownload, sendAutoRunEnded
	t.Cleanup(func() { autoRuns, enqueueDownload, sendAutoRunEnded = previousRuns, previousEnqueue, previousSend })
	autoRuns = map[string]*autoRun{}
	nextID := int64(0)
	enqueueDownload = func(context.Context, models.DBSavedItem) (int64, logging.LogErrorInfo) {
		nextID++
		return nextID, logging.LogErrorInfo{}
	}
	sent := &[]sentSummary{}
	sendAutoRunEnded = func(source string, summary *utils.AutoDownloadSummary) {
		*sent = append(*sent, sentSummary{source, utils.TemplateVars_AutoDownloadSummary(summary, source), *summary})
	}
	return sent
}

// addRunJob queues a job in ctx's run, as the worker would claim it
func addRunJob(t *testing.T, ctx context.Context, title string) database.DownloadQueueJob {
	t.Helper()
	item := models.DBSavedItem{MediaItem: models.MediaItem{Title: title, TMDB_ID: title, Type: "movie"}, Source: models.SourceAutoDownload}
	id, Err := enqueueJob(ctx, item)
	if Err.Message != "" {
		t.Fatal(Err.Message)
	}
	item.AutoDownloadRun, _ = ctx.Value(autoRunKey{}).(string)
	return database.DownloadQueueJob{ID: id, Payload: item}
}

// finishRunJob finishes a job that applied one image
func finishRunJob(job database.DownloadQueueJob) {
	ctx, outcomes := withAutoRunOutcomes(context.Background(), job)
	addAutoRunOutcome(ctx, job.Payload.MediaItem, models.DBPosterSetDetail{}, utils.DownloadOutcome{Applied: []models.ImageFile{{ID: "1", Type: "poster"}}})
	finishAutoRunJob(job, *outcomes, nil)
}

// The summary is sent once, after the check and every download are done
func TestAutoRunSendsOneSummary(t *testing.T) {
	sent := useAutoRuns(t)
	ctx, checked := StartAutoRun(context.Background(), models.SourceAutoDownload)
	first, second := addRunJob(t, ctx, "First"), addRunJob(t, ctx, "Second")
	other := addRunJob(t, context.Background(), "Not in the run")

	finishRunJob(first)
	finishRunJob(second)
	if len(*sent) != 0 {
		t.Fatal("sent while the check was still running")
	}
	third := addRunJob(t, ctx, "Third")
	checked()
	if len(*sent) != 0 {
		t.Fatal("sent while a download was still waiting")
	}
	finishRunJob(other)
	finishAutoRunJob(third, nil, []string{"not found"})
	if len(*sent) != 1 || len(autoRuns) != 0 {
		t.Fatalf("sent %d summaries, %d runs left", len(*sent), len(autoRuns))
	}
	got := (*sent)[0]
	if got.source != models.SourceAutoDownload || got.vars["ItemCount"] != "2" || got.vars["ReasonTitle"] != "2 Images Downloaded, 1 Item Failed" {
		t.Errorf("summary = %s, %v", got.source, got.vars)
	}
}

// Two runs at once each have their own summary
func TestAutoRunsAtTheSameTime(t *testing.T) {
	sent := useAutoRuns(t)
	nightly, nightlyChecked := StartAutoRun(context.Background(), models.SourceAutoDownload)
	updated, updatedChecked := StartAutoRun(context.Background(), models.SourceUpdatedSets)
	a, b := addRunJob(t, nightly, "A"), addRunJob(t, updated, "B")
	nightlyChecked()
	updatedChecked()
	finishRunJob(b)
	finishRunJob(a)
	if len(*sent) != 2 || (*sent)[0].source != models.SourceUpdatedSets || (*sent)[1].source != models.SourceAutoDownload {
		t.Errorf("sent = %+v", *sent)
	}
}

func TestAutoRunRemovedJobs(t *testing.T) {
	sent := useAutoRuns(t)
	ctx, checked := StartAutoRun(context.Background(), models.SourceAutoDownload)
	done, removed, damaged := addRunJob(t, ctx, "Done"), addRunJob(t, ctx, "Removed"), addRunJob(t, ctx, "Damaged")

	// The queue is empty, but the check isn't done
	endLeftAutoRuns(checkedAutoRuns())
	checked()
	finishRunJob(done)
	removeAutoRunJobs(func(id int64) bool { return id == removed.ID })
	if len(*sent) != 0 {
		t.Fatalf("sent while job %d was waiting", damaged.ID)
	}
	// The damaged job never finishes, the empty queue ends the run
	endLeftAutoRuns(checkedAutoRuns())
	if len(*sent) != 1 || (*sent)[0].Removed != 2 || (*sent)[0].vars["ImageCount"] != "1" {
		t.Errorf("sent = %+v", *sent)
	}
}

// The jobs left in the queue after a restart are still summarized
func TestAutoRunAfterARestart(t *testing.T) {
	sent := useAutoRuns(t)
	job := database.DownloadQueueJob{ID: 7, Payload: models.DBSavedItem{MediaItem: models.MediaItem{Title: "Left"}, Source: models.SourceNewEpisodes, AutoDownloadRun: "old"}}
	restoreAutoRuns([]database.DownloadQueueJob{job, {ID: 8, Payload: models.DBSavedItem{Source: models.SourceDownloadWindow}}})
	finishRunJob(job)
	if len(*sent) != 1 || !(*sent)[0].Restarted || (*sent)[0].source != models.SourceNewEpisodes {
		t.Errorf("sent = %+v", *sent)
	}
}

// The outcome is counted with the individual notifications off
func TestSendNotificationCountsForTheRun(t *testing.T) {
	previous := config.Current
	t.Cleanup(func() { config.Current = previous })
	config.Current.Notifications.Enabled = false
	job := database.DownloadQueueJob{Payload: models.DBSavedItem{AutoDownloadRun: "run"}}
	ctx, outcomes := withAutoRunOutcomes(context.Background(), job)
	SendNotification(ctx, utils.DownloadOutcome{Applied: []models.ImageFile{{ID: "1"}}}, models.MediaItem{Title: "Dune"}, models.DBPosterSetDetail{}, "", "", models.SourceAutoDownload, nil)
	if len(*outcomes) != 1 {
		t.Errorf("outcomes = %+v", *outcomes)
	}
}
