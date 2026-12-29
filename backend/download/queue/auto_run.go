package downloadqueue

import (
	"aura/config"
	"aura/database"
	"aura/logging"
	"aura/models"
	"aura/notification"
	"aura/utils"
	"context"
	"strconv"
	"strings"
	"sync"
	"time"
)

// autoRun is an Auto Download run with its downloads, for the summary sent once they're all done
type autoRun struct {
	source   string
	checking bool           // The check is still running, so it can queue more
	waiting  map[int64]bool // The jobs that haven't finished
	summary  utils.AutoDownloadSummary
}

var (
	autoRunsMu sync.Mutex
	autoRuns   = map[string]*autoRun{}

	// Set in tests
	enqueueDownload  = database.EnqueueDownloadQueueJob
	sendAutoRunEnded = sendAutoDownloadSummary
)

type (
	autoRunKey     struct{}
	autoRunJobKey  struct{}
	autoRunOutcome struct {
		item    models.MediaItem
		set     models.DBPosterSetDetail
		outcome utils.DownloadOutcome
	}
)

// StartAutoRun starts an Auto Download run. The jobs added with the returned context are part of it, and checked says no more will be added.
func StartAutoRun(ctx context.Context, source string) (runCtx context.Context, checked func()) {
	autoRunsMu.Lock()
	defer autoRunsMu.Unlock()
	id := strconv.FormatInt(time.Now().UnixNano(), 36)
	for autoRuns[id] != nil {
		id += "a"
	}
	autoRuns[id] = &autoRun{source: source, checking: true, waiting: map[int64]bool{}}
	return context.WithValue(ctx, autoRunKey{}, id), func() {
		autoRunsMu.Lock()
		defer autoRunsMu.Unlock()
		if run := autoRuns[id]; run != nil {
			run.checking = false
			endAutoRun(id)
		}
	}
}

// enqueueJob saves the job in the queue, as part of ctx's Auto Download run when it has one
func enqueueJob(ctx context.Context, item models.DBSavedItem) (jobID int64, Err logging.LogErrorInfo) {
	item.AutoDownloadRun, _ = ctx.Value(autoRunKey{}).(string)
	if item.AutoDownloadRun == "" {
		return enqueueDownload(ctx, item)
	}
	// Locked until the run has the job, as it could finish right away
	autoRunsMu.Lock()
	defer autoRunsMu.Unlock()
	jobID, Err = enqueueDownload(ctx, item)
	if run := autoRuns[item.AutoDownloadRun]; run != nil && Err.Message == "" {
		run.waiting[jobID] = true
	}
	return jobID, Err
}

// restoreAutoRuns continues the runs whose jobs were still in the queue when aura stopped
func restoreAutoRuns(jobs []database.DownloadQueueJob) {
	autoRunsMu.Lock()
	defer autoRunsMu.Unlock()
	for _, job := range jobs {
		id := job.Payload.AutoDownloadRun
		if id == "" {
			continue
		}
		run := autoRuns[id]
		if run == nil {
			run = &autoRun{source: job.Payload.Source, waiting: map[int64]bool{}}
			run.summary.Restarted = true
			autoRuns[id] = run
		}
		run.waiting[job.ID] = true
	}
}

// withAutoRunOutcomes collects what the job does with each set, for its run's summary
func withAutoRunOutcomes(ctx context.Context, job database.DownloadQueueJob) (context.Context, *[]autoRunOutcome) {
	outcomes := &[]autoRunOutcome{}
	if job.Payload.AutoDownloadRun == "" {
		return ctx, outcomes
	}
	return context.WithValue(ctx, autoRunJobKey{}, outcomes), outcomes
}

// addAutoRunOutcome adds a set's outcome to its job's, when the job is part of a run
func addAutoRunOutcome(ctx context.Context, item models.MediaItem, set models.DBPosterSetDetail, outcome utils.DownloadOutcome) {
	if outcomes, ok := ctx.Value(autoRunJobKey{}).(*[]autoRunOutcome); ok {
		*outcomes = append(*outcomes, autoRunOutcome{item, set, outcome})
	}
}

// finishAutoRunJob adds a finished job to its run's summary, and sends it when it was the last one
func finishAutoRunJob(job database.DownloadQueueJob, outcomes []autoRunOutcome, errors []string) {
	id := job.Payload.AutoDownloadRun
	autoRunsMu.Lock()
	defer autoRunsMu.Unlock()
	run := autoRuns[id]
	if run == nil {
		return
	}
	// The job failed before it got to a set, like when the item can't be found
	if len(outcomes) == 0 && len(errors) > 0 {
		item := job.Payload.MediaItem
		item.TMDB_ID, item.LibraryTitle, item.Edition, item.Title = job.Payload.QueueEntry()
		outcomes = []autoRunOutcome{{item: item, outcome: utils.DownloadOutcome{Errors: errors}}}
	}
	for _, o := range outcomes {
		run.summary.Add(o.item, o.set, o.outcome)
	}
	delete(run.waiting, job.ID)
	endAutoRun(id)
}

// removeAutoRunJobs counts the jobs removed from the queue before they finished
func removeAutoRunJobs(removed func(jobID int64) bool) {
	autoRunsMu.Lock()
	defer autoRunsMu.Unlock()
	for id, run := range autoRuns {
		for jobID := range run.waiting {
			if removed(jobID) {
				delete(run.waiting, jobID)
				run.summary.Removed++
			}
		}
		endAutoRun(id)
	}
}

// checkedAutoRuns are the runs that won't add more jobs
func checkedAutoRuns() (ids []string) {
	autoRunsMu.Lock()
	defer autoRunsMu.Unlock()
	for id, run := range autoRuns {
		if !run.checking {
			ids = append(ids, id)
		}
	}
	return ids
}

// endLeftAutoRuns ends runs when the queue is empty, whose last jobs didn't say they finished, like a damaged one
func endLeftAutoRuns(ids []string) {
	autoRunsMu.Lock()
	defer autoRunsMu.Unlock()
	for _, id := range ids {
		if run := autoRuns[id]; run != nil {
			run.summary.Removed += len(run.waiting)
			run.waiting = nil
			endAutoRun(id)
		}
	}
}

// endAutoRun sends the run's summary once its check and downloads are done. autoRunsMu has to be locked.
func endAutoRun(id string) {
	run := autoRuns[id]
	if run.checking || len(run.waiting) > 0 {
		return
	}
	delete(autoRuns, id)
	sendAutoRunEnded(run.source, &run.summary)
}

// sendAutoDownloadSummary sends one notification for everything a run downloaded
func sendAutoDownloadSummary(source string, summary *utils.AutoDownloadSummary) {
	template := config.Current.Notifications.NotificationTemplate.AutodownloadSummary
	if !config.Current.Notifications.Enabled || len(config.Current.Notifications.Providers) == 0 || !template.Enabled || summary.Empty() {
		return
	}
	vars := utils.TemplateVars_AutoDownloadSummary(summary, source)
	msg := notification.Message{
		Title:  utils.RenderTemplate(template.Title, vars),
		Body:   strings.TrimSpace(utils.RenderTemplate(template.Message, vars)),
		Result: summary.Result(),
	}
	notification.SendInBackground(context.Background(), func(ctx context.Context) {
		ctx, ld := logging.CreateLoggingContext(ctx, "Notification - Send Auto Download Summary")
		logAction := ld.AddAction("Sending Auto Download Summary Notification", logging.LevelInfo)
		ctx = logging.WithCurrentAction(ctx, logAction)
		defer ld.Log()
		defer logAction.Complete()
		notification.SendToAll(ctx, msg)
	})
}
