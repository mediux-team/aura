package routes_sonarr_radarr

import (
	"aura/logging"
	"aura/models"
	"aura/utils"
	"context"
	"fmt"
	"sync"
	"time"
)

// Sonarr sends a webhook for each episode of a season, so a show's webhooks wait sonarrBatchDelay for the next one,
// then are handled together. They wait at most sonarrBatchMaxWait. The wait also lets the media server find the new files.
var (
	sonarrBatchDelay   = 10 * time.Second
	sonarrBatchMaxWait = 60 * time.Second
)

type sonarrBatch struct {
	ctx      context.Context // Links the run to the first webhook's request
	payload  SonarrWebHookOnUpgradePayload
	dbItem   models.DBSavedItem // As the first webhook found it, so a season is new for the whole batch
	assets   []models.SavedAsset
	webhooks int
	started  time.Time
	timer    *time.Timer
}

var sonarrBatches = struct {
	sync.Mutex
	byShow map[string]*sonarrBatch // Key: show TMDB ID|library|kind
}{byShow: map[string]*sonarrBatch{}}

// Replaced in tests
var processSonarrBatch = processSonarrDownloadEvent

// batchSonarrWebhook adds the webhook's episodes to the show's batch. New downloads, upgrades and renames have their own batches.
func batchSonarrWebhook(ctx context.Context, payload SonarrWebHookOnUpgradePayload, dbItem models.DBSavedItem, assets []models.SavedAsset) {
	key := dbItem.MediaItem.TMDB_ID + "|" + dbItem.MediaItem.LibraryTitle + "|" + payload.kind()
	sonarrBatches.Lock()
	defer sonarrBatches.Unlock()

	batch, ok := sonarrBatches.byShow[key]
	if !ok {
		batch = &sonarrBatch{ctx: ctx, payload: payload, dbItem: dbItem, assets: assets, started: time.Now()}
		batch.payload.Episodes, batch.payload.RenamedFiles = nil, nil
		sonarrBatches.byShow[key] = batch
	}
	batch.webhooks++
	batch.payload.Episodes = append(batch.payload.Episodes, payload.Episodes...)
	batch.payload.RenamedFiles = append(batch.payload.RenamedFiles, payload.RenamedFiles...)

	wait := min(sonarrBatchDelay, sonarrBatchMaxWait-time.Since(batch.started))
	if batch.timer == nil {
		batch.timer = time.AfterFunc(wait, func() { runSonarrBatch(key, batch) })
	} else {
		batch.timer.Reset(wait)
	}
}

// runSonarrBatch handles the batch's webhooks as one
func runSonarrBatch(key string, batch *sonarrBatch) {
	defer logging.RecoverPanic("Sonarr Webhook")
	sonarrBatches.Lock()
	// Not a newer batch of the show
	if sonarrBatches.byShow[key] != batch {
		sonarrBatches.Unlock()
		return
	}
	delete(sonarrBatches.byShow, key)
	sonarrBatches.Unlock()

	ctx, ld := logging.CreateLoggingContext(batch.ctx, "Handle Sonarr Webhook Background Task")
	defer ld.Recover()
	action := ld.AddAction(fmt.Sprintf("Sonarr Webhook: Processing %s for %s", batch.payload.kind(), utils.MediaItemInText(batch.dbItem.MediaItem)), logging.LevelInfo)
	action.AppendResult("webhooks", batch.webhooks)
	if batch.payload.kind() == "Rename" {
		action.AppendResult("renamed_files", len(batch.payload.RenamedFiles))
	} else {
		action.AppendResult("episodes", len(batch.payload.Episodes))
	}

	processSonarrBatch(logging.WithCurrentAction(ctx, action), batch.payload, batch.dbItem, batch.assets)
	action.Complete()
	ld.Log()
}
