package ej

import (
	"aura/logging"
	"aura/mediaserver/artwork"
	"aura/models"
	"aura/utils"
	"context"
	"fmt"
)

func (e *EJ) DownloadApplyImageToMediaItem(ctx context.Context, item *models.MediaItem, source *artwork.Image) (Err logging.LogErrorInfo) {
	imageFile := source.File
	ctx, logAction := logging.AddSubActionToContext(ctx, fmt.Sprintf(
		"%s: Downloading and Applying %s Image for %s",
		e.Config.Type, utils.GetFileDownloadName(item.Title, imageFile), utils.MediaItemInText(*item),
	), logging.LevelDebug)
	defer logAction.Complete()

	if !models.MediaServerTakesImage(e.Config.Type, imageFile.Type) {
		logAction.SetOutcome(utils.NotTakenOutcome(e.Config.Type, imageFile, false))
		return logging.LogErrorInfo{}
	}
	data, contentType, err := source.Bytes(ctx, e.Config.Type)
	if err.Message != "" {
		return err
	}
	return applyImageToMediaItem(ctx, e.Config, item, imageFile, data, contentType)
}
