package jobs

import (
	"aura/config"
	autodownload "aura/download/auto"
	"aura/logging"
	"aura/mediaserver"
	"aura/mediux"
	"context"
	"time"
)

// checkNewEpisodes runs the AutoDownload check for the shows with new episodes, so their titlecards don't wait for the Auto Download job
func checkNewEpisodes(ctx context.Context) logging.LogErrorInfo {
	shows := mediaserver.CheckForNewEpisodes(ctx, time.Now())
	if len(shows) == 0 {
		return logging.LogErrorInfo{}
	}
	_, Err := autodownload.CheckShowsWithNewEpisodes(ctx, shows)
	return Err
}

func runCheckForNewMediaItemsJobBody(ctx context.Context) {
	// Running until it returns, then how it went
	result := runResult{err: jobStoppedUnexpectedly}
	defer startRun(ctx, JobKeyCheckForNewMediaItems)(&result)
	ctx, ld := logging.CreateLoggingContext(ctx, "Check for New Media Items")
	defer ld.Recover()
	action := ld.AddAction("Check for New Media Items", logging.LevelInfo)
	ctx = logging.WithCurrentAction(ctx, action)
	// Each MediUX path is asked for once per run
	ctx = mediux.OncePerRun(ctx)
	_, Err := mediaserver.CheckForNewMediaItems(ctx)
	if Err.Message == "" {
		Err = checkNewEpisodes(ctx)
	}
	endJob(ctx, action, JobKeyCheckForNewMediaItems, Err)
	result = resultOf(ld, Err.Message)
	ld.Log()
}

func StartCheckForNewMediaItemsJob() error {
	mu.Lock()
	defer mu.Unlock()

	if c == nil {
		logging.LOGGER.Error().Timestamp().Msg("Cron Jobs Scheduler is not initialized")
		return nil
	}

	removeScheduledJob(JobKeyCheckForNewMediaItems)

	enabled, spec := config.Current.Jobs.CheckForNewMediaItems.Resolve(config.JobDefaults.CheckForNewMediaItems)
	if !enabled {
		return nil
	}

	if err := addScheduledJob(JobKeyCheckForNewMediaItems, spec, func() {
		runCheckForNewMediaItemsJobBody(context.Background())
	}); err != nil {
		return err
	}

	return nil
}

func RunCheckForNewMediaItemsJobNow() {
	go func() {
		defer logging.RecoverPanic("Check for New Media Items Job")
		recordManualRun(JobKeyCheckForNewMediaItems)
		runCheckForNewMediaItemsJobBody(withManualRun(context.Background()))
	}()
}
