package tofa

import (
	"aura/config"
	"aura/logging"
	"aura/models"
	"aura/utils"
	"context"
	"fmt"
)

func (t *Tofa) GetMediaItemImage(ctx context.Context, item *models.MediaItem, imageRatingKey string, imageType string) (imageData []byte, Err logging.LogErrorInfo) {
	ctx, logAction := logging.AddSubActionToContext(ctx, fmt.Sprintf(
		"Tofa: Fetching Image (%s) for %s", imageType, utils.MediaItemInText(*item),
	), logging.LevelDebug)
	defer logAction.Complete()

	// The movie or show's own images
	if imageRatingKey == "" || imageRatingKey == item.RatingKey {
		kind := map[string]string{"poster": "poster", "backdrop": "backdrop", "logo": "logo"}[imageType]
		if kind == "" {
			logAction.SetError("Tofa Server does not have this image", "Tofa has a poster, backdrop and logo",
				map[string]any{"image_type": imageType})
			return nil, *logAction.Error
		}
		u, err := apiURL(t.Config.URL, "artwork", item.RatingKey, kind)
		if err != nil {
			logAction.SetError(logging.Error_BaseUrlParsing(err))
			return nil, *logAction.Error
		}
		imageData, Err = getImage(ctx, t.Config, u.String())
		if Err.Message != "" {
			logAction.SetErrorFromInfo(Err)
			return nil, *logAction.Error
		}
		return imageData, logging.LogErrorInfo{}
	}

	// Seasons only have a poster and episodes a still
	if imageType != "poster" && imageType != "thumb" {
		logAction.SetError("Tofa Server does not have this image", "Tofa seasons have a poster and episodes a still",
			map[string]any{"image_rating_key": imageRatingKey, "image_type": imageType})
		return nil, *logAction.Error
	}

	// Season posters and episode stills are cached files on Tofa, found in the show's details
	media, Err := getMedia(ctx, t.Config, item.RatingKey)
	if Err.Message != "" {
		logAction.SetErrorFromInfo(Err)
		return nil, *logAction.Error
	}
	imagePath := ""
	for _, season := range media.Seasons {
		if season.ID == imageRatingKey {
			imagePath = season.PosterPath
		}
		for _, episode := range season.Episodes {
			if episode.ID == imageRatingKey {
				imagePath = episode.StillPath
			}
		}
	}
	if imagePath == "" {
		logAction.SetError("Tofa Server does not have this image", "The season or episode may not have an image yet",
			map[string]any{"image_rating_key": imageRatingKey, "image_type": imageType})
		return nil, *logAction.Error
	}
	imageData, Err = getCachedImage(ctx, t.Config, imagePath)
	if Err.Message != "" {
		logAction.SetErrorFromInfo(Err)
		return nil, *logAction.Error
	}
	return imageData, logging.LogErrorInfo{}
}

// getCachedImage gets one of Tofa's image files, like images/posters/{name}.jpg
func getCachedImage(ctx context.Context, msConfig config.Config_MediaServer, imagePath string) ([]byte, logging.LogErrorInfo) {
	u, err := serverURL(msConfig.URL, "cache", imagePath)
	if err != nil {
		message, help, detail := logging.Error_BaseUrlParsing(err)
		return nil, logging.LogErrorInfo{Message: message, Help: help, Detail: detail}
	}
	return getImage(ctx, msConfig, u.String())
}

func getImage(ctx context.Context, msConfig config.Config_MediaServer, imageURL string) ([]byte, logging.LogErrorInfo) {
	_, respBody, Err := makeRequestWithHeaders(ctx, msConfig, imageURL, "GET", nil, map[string]string{"Accept": "image/*"})
	if Err.Message != "" {
		return nil, Err
	}
	if len(respBody) == 0 {
		return nil, logging.LogErrorInfo{
			Message: "Tofa Server returned an empty image response",
			Help:    "The requested image may not exist",
		}
	}
	return respBody, logging.LogErrorInfo{}
}
