package mediaserver

import (
	"aura/cache"
	"aura/config"
	"aura/database"
	"aura/logging"
	"aura/mediux"
	"aura/models"
	"aura/notification"
	"aura/utils"
	"context"
	"time"
)

// Set in tests
var (
	removeSavedSets = database.DeleteAllPosterSetsForMediaItem
	removeItem      = database.DeleteMediaItemAndIgnoredStatus
)

// missingLongEnough is whether a saved item has been missing from the main media server for days, so its saved sets are removed.
// Only items a library load found gone count, and only while their library is loaded, so a server that's down never removes them.
func missingLongEnough(item database.MediaItemWithFlags, days int, now time.Time) bool {
	if days <= 0 || item.OnServer || item.LastSeenAt == 0 {
		return false
	}
	if cache.LibraryStore.SectionItemCount(item.LibraryTitle) == 0 {
		return false
	}
	return now.Sub(time.Unix(item.LastSeenAt, 0)) >= time.Duration(days)*24*time.Hour
}

// removeMissingItem removes a missing item's saved sets, then the item with its ignore and saved standalone images
func removeMissingItem(ctx context.Context, item database.MediaItemWithFlags) logging.LogErrorInfo {
	if Err := removeSavedSets(ctx, item.TMDB_ID, item.LibraryTitle, item.Edition); Err.Message != "" {
		return Err
	}
	return removeItem(ctx, item.TMDB_ID, item.LibraryTitle, item.Edition)
}

func CheckForMediaItemChanges(ctx context.Context) (Err logging.LogErrorInfo) {
	ctx, logAction := logging.AddSubActionToContext(ctx, "Checking for Media Item changes", logging.LevelDebug)
	defer logAction.Complete()

	// Get all MediaItems from the database
	dbMediaItems, logErr := database.GetAllMediaItemsWithFlags(ctx)
	if logErr.Message != "" {
		logAction.SetError("Failed to retrieve MediaItems from database", "", map[string]any{"error": logErr.Message})
		return *logAction.Error
	}

	// A saved movie replaced by another edition moves to it, rather than being missing
	if moved := carryOverEditionChanges(ctx, dbMediaItems); len(moved) > 0 {
		dbMediaItems, logErr = database.GetAllMediaItemsWithFlags(ctx)
		if logErr.Message != "" {
			logAction.SetError("Failed to retrieve MediaItems from database", "", map[string]any{"error": logErr.Message})
			return *logAction.Error
		}
	}

	// Compare each DB MediaItem's RatingKey with the Cache's RatingKey
	// If different, update the DB MediaItem's RatingKey
	// A DB MediaItem without Saved Sets that is not Ignored is removed by the library load
	// If a DB MediaItem is not found in the Cache AND it has Saved Sets, this is an item we want to keep in the DB but we should send a notification about it so the user can investigate
	// If a DB MediaItem is not found in the Cache AND it is Temp Ignored, this is an item we can remove from the DB
	var checked int
	var missing, removed, removedSaved, rekeyed []string
	removeAfterDays := config.Current.UserPreferences.RemoveMissingSavedItemsAfterDays
	now := time.Now()
	for _, dbItem := range dbMediaItems {
		// The library load keeps the library's other items up to date
		if !dbItem.HasSavedSet && !dbItem.IsIgnored {
			continue
		}
		checked++

		cachedItem, found := cache.LibraryStore.GetMediaItemFromSectionByTMDBIDAndEdition(dbItem.LibraryTitle, dbItem.TMDB_ID, dbItem.Edition)
		if !found {
			mediaItem := models.MediaItem{
				TMDB_ID:      dbItem.TMDB_ID,
				LibraryTitle: dbItem.LibraryTitle,
				Edition:      dbItem.Edition,
				Title:        dbItem.Title,
				Year:         dbItem.Year,
				Type:         dbItem.Type,
			}
			// Only the first time the item is missing, the library load or this check marks it as not on the server
			firstTime := dbItem.OnServer || database.TakeNewlyMissing(dbItem.TMDB_ID, dbItem.LibraryTitle, dbItem.Edition)

			// Missing long enough, its saved sets are removed
			if dbItem.HasSavedSet && missingLongEnough(dbItem, removeAfterDays, now) {
				saved := savedSetsOf(ctx, mediaItem)
				if Err := removeMissingItem(ctx, dbItem); Err.Message != "" {
					logAction.AppendWarning("remove_missing_item_error", Err.Message)
					missing = append(missing, utils.MediaItemInfo(mediaItem))
					continue
				}
				removedSaved = append(removedSaved, utils.MediaItemInfo(mediaItem))
				followUp := logging.FollowUp(ctx)
				logging.Go("Saved Sets Removed Notification", func() {
					sendNotFoundNotification(followUp, mediaItem, saved, utils.ItemMissing{RemoveAfterDays: removeAfterDays, Removed: true})
				})
				continue
			}

			if dbItem.HasSavedSet {
				// Kept for its saved sets, the notification says it's missing
				missing = append(missing, utils.MediaItemInfo(mediaItem))
			} else if dbItem.IsIgnored {
				// An ignored item that's gone is removed
				database.DeleteMediaItemAndIgnoredStatus(ctx, dbItem.TMDB_ID, dbItem.LibraryTitle, dbItem.Edition)
				removed = append(removed, utils.MediaItemInfo(mediaItem))
				firstTime = true
			}

			// Update the Media Item on Server in the DB
			if dbItem.OnServer {
				updateErr := database.UpdateMediaItemOnServer(ctx, dbItem.TMDB_ID, dbItem.LibraryTitle, dbItem.Edition, false)
				if updateErr.Message != "" {
					logAction.AppendWarning("update_on_server_error", updateErr.Message)
				}
			}

			if firstTime {
				saved := []models.SetRef{}
				if dbItem.HasSavedSet {
					saved = savedSetsOf(ctx, mediaItem)
				}
				followUp := logging.FollowUp(ctx)
				missingNote := utils.ItemMissing{Ignored: dbItem.IsIgnored && !dbItem.HasSavedSet}
				if dbItem.HasSavedSet {
					missingNote.RemoveAfterDays = removeAfterDays
				}
				logging.Go("Item Missing Notification", func() { sendNotFoundNotification(followUp, mediaItem, saved, missingNote) })
			}
			continue
		} else if dbItem.RatingKey != cachedItem.RatingKey {
			database.UpdateMediaItem(ctx, *cachedItem)
			rekeyed = append(rekeyed, utils.MediaItemInfo(*cachedItem))
			logAction.AppendResult("updated_items", map[string]any{
				"tmdb_id":        dbItem.TMDB_ID,
				"library_title":  dbItem.LibraryTitle,
				"old_rating_key": dbItem.RatingKey,
				"new_rating_key": cachedItem.RatingKey,
			})
		}
	}

	if len(missing) > 0 {
		logAction.AppendResult("missing_with_saved_sets", missing)
	}
	if len(removed) > 0 {
		logAction.AppendResult("removed_ignored_items", removed)
	}
	if len(removedSaved) > 0 {
		logAction.AppendResult("removed_missing_saved_items", removedSaved)
	}
	logAction.SetOutcomef("%d saved or ignored items checked: %d missing from the media server, %d missing saved items removed, %d ignored items removed, %d with a new rating key",
		checked, len(missing), len(removedSaved), len(removed), len(rekeyed))
	return logging.LogErrorInfo{}
}

// savedSetsOf is the item's saved sets, for the notification
func savedSetsOf(ctx context.Context, mediaItem models.MediaItem) []models.SetRef {
	out, Err := database.GetAllSavedSets(ctx, models.DBFilter{ItemTMDB_ID: mediaItem.TMDB_ID, ItemLibraryTitle: mediaItem.LibraryTitle, ItemsPerPage: -1})
	if Err.Message != "" {
		return nil
	}
	sets := []models.SetRef{}
	for _, item := range out.Items {
		if item.MediaItem.Edition != mediaItem.Edition {
			continue
		}
		for _, set := range item.PosterSets {
			sets = append(sets, models.SetRef{PosterSet: set.PosterSet})
		}
	}
	return sets
}

// sendNotFoundNotification says the item isn't on the media server. saved is its saved sets, missing is what aura did about it.
func sendNotFoundNotification(ctx context.Context, mediaItem models.MediaItem, saved []models.SetRef, missing utils.ItemMissing) {
	// If notifications are disabled, skip
	if !config.Current.Notifications.Enabled {
		return
	}

	// If notification providers are not configured, skip
	if len(config.Current.Notifications.Providers) == 0 {
		return
	}

	// If check for media item changes job notification is disabled, skip
	template := config.Current.Notifications.NotificationTemplate.CheckForMediaItemChangesJob
	if !template.Enabled {
		return
	}

	vars := utils.TemplateVars_CheckForMediaItemChangesJob(mediaItem, saved, missing)
	msg := notification.Message{
		Title:   utils.RenderTemplate(template.Title, vars),
		Body:    utils.RenderTemplate(template.Message, vars),
		Item:    notification.ItemName(mediaItem.Title, mediaItem.Year),
		ItemURL: mediux.TitlePageURL(mediaItem.Type, mediaItem.TMDB_ID),
		Library: mediaItem.LibraryTitle,
		Result:  notification.ResultWarning,
	}
	if template.IncludeImage {
		// The item's own poster
		if mediuxInfo, Err := mediux.GetBaseItemInfoByTMDB_ID(mediaItem.TMDB_ID, mediaItem.Type); Err.Message == "" {
			msg.ImageURL = mediuxInfo.PosterURL
		}
	}

	ctx, ld := logging.CreateLoggingContext(ctx, "Notification - Send Not Found Alert")
	logAction := ld.AddAction("Sending Not Found Notification", logging.LevelInfo)
	ctx = logging.WithCurrentAction(ctx, logAction)
	defer ld.Log()
	defer logAction.Complete()
	notification.SendToAll(ctx, msg)
}
