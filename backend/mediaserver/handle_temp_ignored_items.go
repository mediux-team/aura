package mediaserver

import (
	"aura/config"
	"aura/database"
	"aura/logging"
	"aura/mediux"
	"aura/models"
	"aura/notification"
	"aura/utils"
	"context"
	"slices"
	"strings"
)

// Set in tests
var (
	getIgnoredStandalone = mediux.GetStandaloneAssets
	reIgnoreItem         = database.IgnoreMediaItem
)

func HandleTempIgnoredItems(ctx context.Context) (Err logging.LogErrorInfo) {
	ctx, logAction := logging.AddSubActionToContext(ctx, "Handling Temp Ignored Items", logging.LevelInfo)
	defer logAction.Complete()

	// Get all temp ignored items from the database
	tempIgnoredItems, dbErr := database.GetTempIgnoredItems(ctx)
	if dbErr.Message != "" {
		return dbErr
	}

	// Items whose sets haven't changed on MediUX use their kept copies
	mediux.RefreshTitleIndex(ctx)
	ctx = mediux.ReuseUnchanged(ctx)

	stopped := 0
	for _, mediaItem := range tempIgnoredItems {
		if checkTempIgnoredItem(ctx, mediaItem) {
			stopped++
		}
	}
	logAction.SetOutcomef("%d ignored items checked, %d have sets or standalone images now", len(tempIgnoredItems), stopped)
	return logging.LogErrorInfo{}
}

// checkTempIgnoredItem stops ignoring the item when it has sets or standalone images, or new ones, and says so. It's written as an item run.
func checkTempIgnoredItem(ctx context.Context, mediaItem models.MediaItem) (stopped bool) {
	ctx, ld := logging.ItemRun(ctx, utils.MediaItemInfo(mediaItem))
	defer ld.Log()
	// Debug until the item has sets
	step := ld.AddAction(ld.Message, logging.LevelDebug)
	ctx = logging.WithCurrentAction(ctx, step)
	defer step.Complete()
	step.AppendResult("ignored", mediaItem.IgnoredMode)

	var sets []models.SetRef
	switch mediaItem.Type {
	case "movie":
		setItems := map[string]models.IncludedItem{}
		// For Movies, we get Movie Sets and Movie Collection Sets
		movieSets, _ := mediux.GetMovieItemSets(ctx, mediaItem.TMDB_ID, mediaItem.LibraryTitle, mediaItem.Edition, &setItems)
		collectionSets, _ := mediux.GetMovieItemCollectionSets(ctx, mediaItem.TMDB_ID, mediaItem.LibraryTitle, mediaItem.Edition, &setItems)
		sets = append(movieSets, collectionSets...)
	case "show":
		sets, _, _ = mediux.GetShowItemSets(ctx, mediaItem.TMDB_ID, mediaItem.LibraryTitle, mediaItem.Edition)
	}
	numOfSets := len(sets)

	// Standalone images count like sets
	standalone, assetsErr := getIgnoredStandalone(ctx, mediaItem.Type, mediaItem.TMDB_ID, nil)
	if assetsErr.Message != "" {
		step.AppendWarning("standalone_images", assetsErr.Message)
		standalone = nil
	}

	newSets, newStandalone := whatEndsIgnore(mediaItem, sets, standalone)
	if len(newSets) == 0 && len(newStandalone) == 0 {
		// Items ignored before 1.1.0 start counting new standalone images from the ones they have now
		if mediaItem.IgnoredMode == "until-new-set-available" && !mediaItem.IgnoredStandaloneRecorded && assetsErr.Message == "" {
			ids := []string{}
			for _, asset := range standalone {
				ids = append(ids, asset.ID)
			}
			saved := database.WithIgnoredStandalone(strings.Join(mediaItem.IgnoredSets, ","), ids)
			if Err := reIgnoreItem(ctx, mediaItem.TMDB_ID, mediaItem.LibraryTitle, mediaItem.Edition, mediaItem.IgnoredMode, saved); Err.Message != "" {
				step.AppendWarning("standalone_images", "Failed to record the standalone images: "+Err.Message)
			}
		}
		step.SetOutcomef("still ignored, %d sets and %d standalone images, %d sets when it was ignored", numOfSets, len(standalone), len(mediaItem.IgnoredSets))
		return false
	}

	if dbErr := database.StopIgnoringMediaItem(ctx, mediaItem.TMDB_ID, mediaItem.LibraryTitle, mediaItem.Edition); dbErr.Message != "" {
		step.SetErrorFromInfo(dbErr)
		return false
	}
	step.Level = logging.LevelInfo
	step.SetOutcomef("not ignored anymore, %d sets and %d standalone images now, %d sets when it was ignored", numOfSets, len(standalone), len(mediaItem.IgnoredSets))
	untilNew := mediaItem.IgnoredMode == "until-new-set-available"
	followUp := logging.FollowUp(ctx)
	logging.Go("Temp Ignored Item Notification", func() { sendNotification(followUp, mediaItem, newSets, newStandalone, untilNew) })
	return true
}

// whatEndsIgnore is the sets and standalone images that end the item's ignore, none when it stays ignored.
// Until a new set, they're the ones the item didn't have when it was ignored.
func whatEndsIgnore(item models.MediaItem, sets []models.SetRef, standalone []models.StandaloneAsset) ([]models.SetRef, []models.StandaloneAsset) {
	switch item.IgnoredMode {
	case "until-set-available":
		return sets, standalone
	case "until-new-set-available":
		newSets := slices.DeleteFunc(slices.Clone(sets), func(set models.SetRef) bool { return slices.Contains(item.IgnoredSets, set.ID) })
		// Items ignored before 1.1.0 don't know their standalone images yet
		if !item.IgnoredStandaloneRecorded {
			return newSets, nil
		}
		newStandalone := slices.DeleteFunc(slices.Clone(standalone), func(asset models.StandaloneAsset) bool {
			return slices.Contains(item.IgnoredStandalone, asset.ID)
		})
		return newSets, newStandalone
	}
	return nil, nil
}

// sendNotification says the ignored item has sets or standalone images now. They're every one, or only the new ones when newSets is true.
func sendNotification(ctx context.Context, mediaItem models.MediaItem, sets []models.SetRef, standalone []models.StandaloneAsset, newSets bool) {
	// If notifications are disabled, skip
	if !config.Current.Notifications.Enabled {
		return
	}

	// If notification providers are not configured, skip
	if len(config.Current.Notifications.Providers) == 0 {
		return
	}

	// If new sets available for ignored items notification is disabled, skip
	template := config.Current.Notifications.NotificationTemplate.NewSetsAvailableForIgnoredItems
	if !template.Enabled {
		return
	}

	vars := utils.TemplateVars_NewSetsAvailableForIgnoredItems(mediaItem, sets, standalone, newSets)
	msg := NewSetsMessage(mediaItem, sets)
	msg.Title = utils.RenderTemplate(template.Title, vars)
	msg.Body = utils.RenderTemplate(template.Message, vars)
	if template.IncludeImage {
		// The item's own poster
		if mediuxInfo, Err := mediux.GetBaseItemInfoByTMDB_ID(mediaItem.TMDB_ID, mediaItem.Type); Err.Message == "" {
			msg.ImageURL = mediuxInfo.PosterURL
		}
	}

	ctx, ld := logging.CreateLoggingContext(ctx, "Notification - Send Temp Ignored Item Update")
	logAction := ld.AddAction("Sending Temp Ignored Item Update Notification", logging.LevelInfo)
	ctx = logging.WithCurrentAction(ctx, logAction)
	defer ld.Log()
	defer logAction.Complete()
	notification.SendToAll(ctx, msg)
}

// newSetLinks is how many sets a new sets notification links to
const newSetLinks = 3

// NewSetsMessage is a new sets notification without its text: the item, a link to each set by its creator, and its other sets
func NewSetsMessage(mediaItem models.MediaItem, sets []models.SetRef) notification.Message {
	page := mediux.TitlePageURL(mediaItem.Type, mediaItem.TMDB_ID)
	msg := notification.Message{
		Item:    notification.ItemName(mediaItem.Title, mediaItem.Year),
		ItemURL: page,
		Library: mediaItem.LibraryTitle,
	}
	for _, set := range sets[:min(len(sets), newSetLinks)] {
		msg.Links = append(msg.Links, notification.Link{Label: set.Creator, URL: mediux.SetPageURL(set.Type, set.ID)})
	}
	msg.Links = append(msg.Links, notification.Link{Label: "All Sets", URL: page})
	return msg
}

func getMainImage(images []models.ImageFile) models.ImageFile {
	hasPosterImage := false
	hasBackdropImage := false
	var posterImage models.ImageFile
	var backdropImage models.ImageFile
	for _, image := range images {
		switch image.Type {
		case "poster":
			hasPosterImage = true
			posterImage = image
		case "backdrop":
			hasBackdropImage = true
			backdropImage = image
		}
	}

	if hasPosterImage {
		return posterImage
	} else if hasBackdropImage {
		return backdropImage
	}
	return images[0]
}
