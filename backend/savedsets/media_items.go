package savedsets

import (
	"aura/cache"
	"aura/database"
	"aura/logging"
	"aura/mediaserver"
	"aura/mediux"
	"aura/models"
	"aura/tasks"
	"aura/utils"
	"context"
	"errors"
	"fmt"
	"sync"
)

// The Media Items page's Bulk Edit actions, besides ActionNotifyOn and ActionNotifyOff
const (
	ItemsIgnoreAlways      = "ignore_always"        // Always ignore the items
	ItemsIgnoreUntilNewSet = "ignore_until_new_set" // Ignore the items until they have a new set or standalone image
	ItemsStopIgnoring      = "stop_ignoring"        // Stop ignoring the items
)

// ItemsBulkResult is what a Media Items Bulk Edit action did
type ItemsBulkResult struct {
	Action  string `json:"action"`
	Done    int    `json:"done"`    // Items the action was done for
	Skipped int    `json:"skipped"` // Items it isn't for: saved items when ignoring, items that aren't saved when notifying
}

// Replaced in tests
var (
	findLibraryItem    = cache.LibraryStore.GetMediaItemFromSectionByTMDBIDAndEdition
	ignoreItem         = database.IgnoreMediaItem
	stopIgnoringItem   = database.StopIgnoringMediaItem
	ignoreUntilNewSets = mediaserver.IgnoreUntilNewSets
	refreshTitleIndex  = mediux.RefreshTitleIndex
)

// itemsTitles are what each action does, for the notifications
var itemsTitles = map[string]string{
	ItemsIgnoreAlways:      "Always ignore %d %s",
	ItemsIgnoreUntilNewSet: "Ignore %d %s until a new set",
	ItemsStopIgnoring:      "Stop ignoring %d %s",
	ActionNotifyOn:         "Notify on new sets for %d %s",
	ActionNotifyOff:        "Stop notifying on new sets for %d %s",
}

// itemsBulkMu makes sure two actions don't start at once
var itemsBulkMu sync.Mutex

// StartItemsBulk runs a Bulk Edit action on the main media server's items, as a background task. The task's result is an ItemsBulkResult.
func StartItemsBulk(action string, items []Item) (tasks.Task, error) {
	title, ok := itemsTitles[action]
	if !ok {
		return tasks.Task{}, fmt.Errorf("unknown action %q", action)
	}
	if len(items) == 0 {
		return tasks.Task{}, errors.New("no items were chosen")
	}
	itemsBulkMu.Lock()
	defer itemsBulkMu.Unlock()
	if _, running := tasks.Running(tasks.KindMediaItemsBulk); running {
		return tasks.Task{}, errors.New("wait for the last Bulk Edit action to finish")
	}
	noun := "items"
	if len(items) == 1 {
		noun = "item"
	}
	return tasks.Start(tasks.KindMediaItemsBulk, fmt.Sprintf(title, len(items), noun), len(items), func(task *tasks.Handle) {
		ctx, ld := logging.CreateLoggingContext(context.Background(), "Media Items Bulk Edit")
		logAction := ld.AddAction(fmt.Sprintf("Bulk Edit: %s %d Items", action, len(items)), logging.LevelInfo)
		ctx = logging.WithCurrentAction(ctx, logAction)
		defer ld.Log()

		result := runItemsBulk(ctx, action, items, task)
		logAction.AppendResult("done", result.Done)
		logAction.AppendResult("skipped", result.Skipped)
		logAction.Complete()
		task.Finish(result)
	}), nil
}

// CancelItemsBulk stops the running Media Items Bulk Edit action, the items already done stay changed
func CancelItemsBulk() (task tasks.Task, cancelled bool) {
	task, running := tasks.Running(tasks.KindMediaItemsBulk)
	if !running {
		return tasks.Task{}, false
	}
	return task, tasks.Cancel(task.ID)
}

func runItemsBulk(ctx context.Context, action string, items []Item, task *tasks.Handle) ItemsBulkResult {
	result := ItemsBulkResult{Action: action}
	if action == ItemsIgnoreUntilNewSet || action == ActionNotifyOn {
		// Items whose sets haven't changed on MediUX use their kept copies
		refreshTitleIndex(ctx)
		ctx = mediux.ReuseUnchanged(ctx)
	}
	for i, chosen := range items {
		// Cancelled between items, so none is left half done
		if task.Context().Err() != nil {
			return result
		}
		item, found := findLibraryItem(chosen.LibraryTitle, chosen.TMDB_ID, chosen.Edition)
		if !found {
			task.AddError(fmt.Sprintf("%s (%s) isn't on your media server anymore", chosen.TMDB_ID, chosen.LibraryTitle))
			continue
		}
		task.Progress(i, item.Title)
		done, err := runItemAction(ctx, action, *item)
		switch {
		case err != nil:
			task.AddError(fmt.Sprintf("%s: %s", item.Title, err))
		case done:
			result.Done++
		default:
			result.Skipped++
		}
	}
	task.Progress(len(items), "")
	return result
}

// runItemAction runs the action on one item, written as an item run. done is false when the action isn't for the item.
func runItemAction(ctx context.Context, action string, item models.MediaItem) (done bool, err error) {
	ctx, ld := logging.ItemRun(ctx, utils.MediaItemInfo(item))
	defer ld.Log()
	step := ld.AddAction(ld.Message, logging.LevelDebug)
	ctx = logging.WithCurrentAction(ctx, step)
	defer step.Complete()

	saved := len(item.DBSavedSets) > 0
	var Err logging.LogErrorInfo
	switch action {
	case ItemsIgnoreAlways, ItemsIgnoreUntilNewSet:
		// Saved items can't be ignored
		if saved {
			step.SetOutcome("skipped, it has a saved set")
			return false, nil
		}
		if action == ItemsIgnoreAlways {
			Err = ignoreItem(ctx, item.TMDB_ID, item.LibraryTitle, item.Edition, "always", "")
			break
		}
		// An item already waiting for a set keeps the sets it was ignored with, so one it hasn't been checked for still counts
		if item.IgnoredInDB && item.IgnoredMode != "always" {
			step.SetOutcome("already ignored " + item.IgnoredMode)
			return true, nil
		}
		var mode string
		if mode, Err = ignoreUntilNewSets(ctx, item); Err.Message == "" {
			step.SetOutcome("ignored " + mode)
		}
	case ItemsStopIgnoring:
		if item.IgnoredInDB {
			Err = stopIgnoringItem(ctx, item.TMDB_ID, item.LibraryTitle, item.Edition)
		}
	case ActionNotifyOn:
		if !saved {
			step.SetOutcome("skipped, it has no saved set")
			return false, nil
		}
		// An item already notified about keeps its known sets, so a new set it hasn't been told about still notifies
		var watching bool
		watching, Err = isItemWatched(ctx, item.TMDB_ID, item.LibraryTitle, item.Edition)
		if Err.Message == "" && !watching {
			Err = watchItem(ctx, item)
		}
	case ActionNotifyOff:
		Err = stopWatching(ctx, item.TMDB_ID, item.LibraryTitle, item.Edition)
	}
	if Err.Message != "" {
		step.SetErrorFromInfo(Err)
		return false, infoError(Err)
	}
	return true, nil
}
