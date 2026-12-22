package silo

import (
	"aura/logging"
	"aura/mediaserver/artwork"
	"aura/mediux"
	"aura/models"
	"aura/utils"
	"context"
	"fmt"
	"sync"
)

type directArtworkKey struct{}

// WithArtworkBatch keeps a plugin refresh for one slot from replacing a PNG
// uploaded directly for another slot on the same item.
func WithArtworkBatch(ctx context.Context, files []models.ImageFile) context.Context {
	if len(files) < 2 {
		return ctx // A single image's resolved URL or PNG decides how to apply it.
	}
	// Only look up legacy files if Silo would use the plugin. All concurrent
	// uploads for the item need the same decision before scheduling a refresh.
	direct := sync.OnceValue(func() bool {
		for _, file := range files {
			if !models.MediaServerTakesImage("Silo", file.Type) || mediux.UsesJPG(file) {
				continue
			}
			ext, err := mediux.ImageExtension(ctx, file)
			if err.Message == "" && ext != "" && !artwork.SupportsImageFormat("Silo", ext) {
				return true
			}
		}
		return false
	})
	return context.WithValue(ctx, directArtworkKey{}, direct)
}

func (s *Silo) DownloadApplyImageToMediaItem(ctx context.Context, item *models.MediaItem, source *artwork.Image) (Err logging.LogErrorInfo) {
	imageFile := source.File
	ctx, logAction := logging.AddSubActionToContext(ctx, fmt.Sprintf(
		"Silo: Downloading and Applying %s Image for %s", utils.GetFileDownloadName(item.Title, imageFile), utils.MediaItemInText(*item)),
		logging.LevelDebug)
	defer logAction.Complete()
	Err = logging.LogErrorInfo{}

	// Determine the Item Rating Key from Silo
	itemRatingKey := getItemRatingKeyFromImageFile(*item, imageFile)
	if itemRatingKey == "" {
		logAction.SetError("Failed to determine Rating Key for Media Item", "Ensure the Media Item and Image File data are correct", nil)
		return *logAction.Error
	}
	logAction.AppendResult("image_rating_key", itemRatingKey)

	if !models.MediaServerTakesImage(s.Config.Type, imageFile.Type) {
		logAction.SetOutcome(utils.NotTakenOutcome(s.Config.Type, imageFile, false))
		return logging.LogErrorInfo{}
	}

	direct, _ := ctx.Value(directArtworkKey{}).(func() bool)
	apply := func() logging.LogErrorInfo {
		return source.Import(ctx, "Silo", func(remote artwork.Remote) logging.LogErrorInfo {
			// The plugin fetches public URLs and cannot import our in-memory PNG.
			if remote.URL != "" && auraPluginActive(ctx, s, item.LibraryTitle) && (direct == nil || !direct()) {
				scheduleUnlockAndRefresh(ctx, s, *item)
				logAction.AppendResult("aura_plugin", "Silo will refresh the item to get the image from the aura plugin")
				return logging.LogErrorInfo{}
			}
			return applyImageToMediaItem(ctx, s.Config, item, itemRatingKey, remote, imageFile.Type)
		})
	}
	Err = apply()
	if Err.Message == "" {
		return logging.LogErrorInfo{}
	}
	if !isNotFoundError(Err) {
		return Err
	}

	// If the item was not found, Silo may have changed its Content ID
	// Get the latest Media Item details, which finds the new Content ID, and try again
	logAction.AppendWarning("message", "Media item not found on Silo server, getting the latest details and trying again")
	found, Err := s.GetMediaItemDetails(ctx, item)
	if Err.Message != "" || !found {
		logAction.SetErrorFromInfo(Err)
		return *logAction.Error
	}
	itemRatingKey = getItemRatingKeyFromImageFile(*item, imageFile)
	if itemRatingKey == "" {
		logAction.SetError("Failed to determine Rating Key for Media Item", "Ensure the Media Item and Image File data are correct", nil)
		return *logAction.Error
	}
	logAction.AppendResult("new_image_rating_key", itemRatingKey)

	return apply()
}
