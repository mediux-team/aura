package routes_sonarr_radarr

import (
	"aura/logging"
	"aura/models"
	"aura/utils"
	"context"
	"fmt"
	"strconv"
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
	byShow map[string]*sonarrBatch // Key: show TMDB ID|library|is upgrade
}{byShow: map[string]*sonarrBatch{}}

// Replaced in tests
var processSonarrBatch = processSonarrDownloadEvent

// batchSonarrWebhook adds the webhook's episodes to the show's batch. New downloads and upgrades have their own batches.
func batchSonarrWebhook(ctx context.Context, payload SonarrWebHookOnUpgradePayload, dbItem models.DBSavedItem, assets []models.SavedAsset) {
	key := dbItem.MediaItem.TMDB_ID + "|" + dbItem.MediaItem.LibraryTitle + "|" + strconv.FormatBool(payload.IsUpgrade)
	sonarrBatches.Lock()
	defer sonarrBatches.Unlock()

	batch, ok := sonarrBatches.byShow[key]
	if !ok {
		batch = &sonarrBatch{ctx: ctx, payload: payload, dbItem: dbItem, assets: assets, started: time.Now()}
		batch.payload.Episodes = nil
		sonarrBatches.byShow[key] = batch
	}
	batch.webhooks++
	batch.payload.Episodes = append(batch.payload.Episodes, payload.Episodes...)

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

	eventType := "Download"
	if batch.payload.IsUpgrade {
		eventType = "Upgrade"
	}
	ctx, ld := logging.CreateLoggingContext(batch.ctx, "Handle Sonarr Webhook Background Task")
	defer ld.Recover()
	action := ld.AddAction(fmt.Sprintf("Sonarr Webhook: Processing %s for %s", eventType, utils.MediaItemInfo(batch.dbItem.MediaItem)), logging.LevelInfo)
	action.AppendResult("webhooks", batch.webhooks)
	action.AppendResult("episodes", len(batch.payload.Episodes))

	processSonarrBatch(logging.WithCurrentAction(ctx, action), batch.payload, batch.dbItem, batch.assets)
	action.Complete()
	ld.Log()
}
