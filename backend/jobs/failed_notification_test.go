package jobs

import (
	"aura/config"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestShouldNotifyFailure(t *testing.T) {
	const key JobKey = "test_job"
	t.Cleanup(func() { delete(failures, key) })
	now := time.Date(2026, 12, 22, 3, 0, 0, 0, time.UTC)
	check := func(name string, failed, manual, runsOften bool, at time.Time, want bool) {
		t.Helper()
		if got := shouldNotifyFailure(key, failed, manual, runsOften, at); got != want {
			t.Errorf("%s = %v, want %v", name, got, want)
		}
	}

	// A daily job tells about its first failure, then once a day
	check("started by hand", true, true, false, now, false)
	check("first failure", true, false, false, now, true)
	check("again soon after", true, false, false, now.Add(6*time.Hour), false)
	check("the next day", true, false, false, now.Add(24*time.Hour-time.Second), true)
	check("worked", false, false, false, now.Add(25*time.Hour), false)
	check("failed after it worked", true, false, false, now.Add(26*time.Hour), true)
	check("worked when started by hand", false, true, false, now.Add(27*time.Hour), false)

	// A job that runs often has to fail twice in a row
	check("often, first failure", true, false, true, now, false)
	check("often, worked", false, false, true, now.Add(10*time.Minute), false)
	check("often, failed again", true, false, true, now.Add(20*time.Minute), false)
	check("often, twice in a row", true, false, true, now.Add(30*time.Minute), true)
	check("often, three times", true, false, true, now.Add(40*time.Minute), false)
}

func TestFailedJobSendsNotification(t *testing.T) {
	bodies := make(chan string, 5)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		bodies <- string(body)
	}))
	t.Cleanup(server.Close)
	previous := config.Current
	t.Cleanup(func() {
		config.Current = previous
		delete(failures, JobKeyBackupDatabase)
		delete(lastRuns, JobKeyBackupDatabase)
	})
	config.Current = config.DefaultConfig()
	config.Current.Notifications.Enabled = true
	config.Current.Notifications.Providers = []config.Config_Notification_Provider{
		{Provider: "Webhook", Enabled: true, Webhook: &config.Config_Notification_Webhook{URL: server.URL}},
	}

	run := func(ctx context.Context, message string) {
		startRun(ctx, JobKeyBackupDatabase)(&runResult{err: message})
	}
	run(context.Background(), "")
	run(withManualRun(context.Background()), "The disk is full")
	config.Current.Notifications.NotificationTemplate.JobFailed.Enabled = false
	run(context.Background(), "The disk is full")
	config.Current.Notifications.NotificationTemplate.JobFailed.Enabled = true
	run(context.Background(), "")
	run(context.Background(), "The disk is full")

	select {
	case body := <-bodies:
		if !strings.Contains(body, "The Backup Database job failed.") || !strings.Contains(body, "Error: The disk is full") {
			t.Errorf("body = %s", body)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no notification was sent")
	}
	select {
	case body := <-bodies:
		t.Errorf("another notification was sent: %s", body)
	case <-time.After(200 * time.Millisecond):
	}
}
