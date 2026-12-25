package jobs

import (
	"aura/config"
	"aura/logging"
	"aura/mediaserver"
	"context"
)

func runCheckForChangedImagesJobBody(ctx context.Context) {
	// Running until it returns, then how it went
	result := runResult{err: jobStoppedUnexpectedly}
	defer startRun(ctx, JobKeyCheckForChangedImages)(&result)
	ctx, ld := logging.CreateLoggingContext(ctx, "Check for Changed Images")
	defer ld.Recover()
	action := ld.AddAction("Check for Changed Images", logging.LevelInfo)
	ctx = logging.WithCurrentAction(ctx, action)
	Err := mediaserver.CheckForChangedImages(ctx)
	endJob(ctx, action, JobKeyCheckForChangedImages, Err)
	result = resultOf(ld, Err.Message)
	ld.Log()
}

func StartCheckForChangedImagesJob() error {
	mu.Lock()
	defer mu.Unlock()

	if c == nil {
		logging.LOGGER.Error().Timestamp().Msg("Cron Jobs Scheduler is not initialized")
		return nil
	}

	removeScheduledJob(JobKeyCheckForChangedImages)

	enabled, spec := config.Current.Jobs.CheckForChangedImages.Resolve(config.JobDefaults.CheckForChangedImages)
	if !enabled {
		return nil
	}

	if err := addScheduledJob(JobKeyCheckForChangedImages, spec, func() {
		runCheckForChangedImagesJobBody(context.Background())
	}); err != nil {
		return err
	}

	return nil
}

func RunCheckForChangedImagesJobNow() {
	go func() {
		defer logging.RecoverPanic("Check for Changed Images Job")
		recordManualRun(JobKeyCheckForChangedImages)
		runCheckForChangedImagesJobBody(withManualRun(context.Background()))
	}()
}
