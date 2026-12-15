package ej

import (
	"aura/config"
	"aura/logging"
	"aura/mediaserver/localimage"
	"aura/mediux"
	"aura/models"
	"aura/utils"
	"context"
	"fmt"
)

func (e *EJ) DownloadApplyImageToMediaItem(ctx context.Context, item *models.MediaItem, imageFile models.ImageFile) (Err logging.LogErrorInfo) {
	ctx, logAction := logging.AddSubActionToContext(ctx, fmt.Sprintf(
		"%s: Downloading and Applying %s Image for %s",
		e.Config.Type, utils.GetFileDownloadName(item.Title, imageFile), utils.MediaItemInfo(*item),
	), logging.LevelDebug)
	defer logAction.Complete()

	// Jellyfin and Emby have no square art, so it's only saved
	saveLocally := config.Current.Images.SaveImagesLocally.Enabled && e.Config.IsMain()
	taken := models.MediaServerTakesImage(e.Config.Type, imageFile.Type)
	if !taken && !saveLocally {
		logAction.SetOutcome(utils.NotTakenOutcome(e.Config.Type, imageFile, false))
		return logging.LogErrorInfo{}
	}

	// Get the Image from MediUX
	// mediux.GetImage will handle checking the temp folder and caching based on config
	imageData, imageType, Err := mediux.GetImage(ctx, imageFile, mediux.ImageQualityOriginal, utils.ImageLabel(item.Title, item.Year, item.LibraryTitle, imageFile))
	if Err.Message != "" {
		return Err
	}

	// If SaveImageLocally is enabled, save the image next to the content as well
	// Only the main media server saves images locally
	if saveLocally {
		Err = localimage.SaveImageLocally(ctx, item, imageFile, imageData, imageType, e.GetMediaItemDetails)
		if Err.Message != "" {
			return Err
		}
	}
	if !taken {
		logAction.SetOutcome(utils.NotTakenOutcome(e.Config.Type, imageFile, true))
		return logging.LogErrorInfo{}
	}

	// Apply the Image to the Media Item
	Err = applyImageToMediaItem(ctx, e.Config, item, imageFile, imageData, imageType)
	if Err.Message != "" {
		return Err
	}

	Err = logging.LogErrorInfo{}
	return Err
}
