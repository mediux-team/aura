package jobs

import (
	"aura/config"
	"aura/logging"
	"aura/notification"
	"aura/utils"
	"context"
	"time"
)

// failedReminder is how long until a job that keeps failing is notified again, just under a day for daily jobs
const failedReminder = 20 * time.Hour

// jobFailures is how a job's scheduled runs failed since it last worked
type jobFailures struct {
	inARow     int
	notifiedAt time.Time
}

// jobNames is each job's name. The jobs can't use jobDefinitions, which refers to them.
var jobNames = map[JobKey]string{}

func init() {
	for _, def := range jobDefinitions {
		jobNames[def.Key] = def.Name
	}
}

var failures = map[JobKey]jobFailures{} // Uses runsMu

// shouldNotifyFailure counts a job's failed run, and is whether to send a notification for it.
// A job that runs every hour or more often has to fail twice in a row. runsMu has to be locked.
func shouldNotifyFailure(key JobKey, failed, manual, runsOften bool, now time.Time) bool {
	if !failed {
		delete(failures, key)
		return false
	}
	// A run started from the Jobs page shows its error there
	if manual {
		return false
	}
	failure := failures[key]
	failure.inARow++
	send := (!runsOften || failure.inARow > 1) && (failure.notifiedAt.IsZero() || now.Sub(failure.notifiedAt) >= failedReminder)
	if send {
		failure.notifiedAt = now
	}
	failures[key] = failure
	return send
}

// sendJobFailedNotification says a job failed, why, and when it runs next
func sendJobFailedNotification(key JobKey, message string, next time.Time) {
	template := config.Current.Notifications.NotificationTemplate.JobFailed
	if !config.Current.Notifications.Enabled || len(config.Current.Notifications.Providers) == 0 || !template.Enabled {
		return
	}
	vars := utils.TemplateVars_JobFailed(jobNames[key], message, next)
	msg := notification.Message{
		Title:  utils.RenderTemplate(template.Title, vars),
		Body:   utils.RenderTemplate(template.Message, vars),
		Result: notification.ResultError,
	}
	notification.SendInBackground(context.Background(), func(ctx context.Context) {
		ctx, ld := logging.CreateLoggingContext(ctx, "Notification - Send Job Failed Alert")
		logAction := ld.AddAction("Sending Job Failed Notification", logging.LevelInfo)
		ctx = logging.WithCurrentAction(ctx, logAction)
		defer ld.Log()
		defer logAction.Complete()
		notification.SendToAll(ctx, msg)
	})
}
