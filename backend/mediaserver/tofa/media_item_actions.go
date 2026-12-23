package tofa

import (
	"aura/logging"
	"aura/models"
	"aura/utils"
	"context"
	"fmt"
	"net/url"
)

// ItemPageURL is the item's page in the Tofa web app
func (t *Tofa) ItemPageURL(ctx context.Context, item models.MediaItem) (string, logging.LogErrorInfo) {
	if item.RatingKey == "" {
		return "", logging.LogErrorInfo{}
	}
	return t.Config.WebURL() + "/media/" + url.PathEscape(item.RatingKey), logging.LogErrorInfo{}
}

// CollectionPageURL is the collection's page in the Tofa web app
func (t *Tofa) CollectionPageURL(ctx context.Context, collection models.CollectionItem) (string, logging.LogErrorInfo) {
	if collection.RatingKey == "" {
		return "", logging.LogErrorInfo{}
	}
	return t.Config.WebURL() + "/collections/" + url.PathEscape(collection.RatingKey), logging.LogErrorInfo{}
}

// RefreshMediaItemMetadata asks Tofa to refresh the movie or show, seasons and episodes are refreshed with it
func (t *Tofa) RefreshMediaItemMetadata(ctx context.Context, item *models.MediaItem, refreshRatingKey string, updateImage bool) (Err logging.LogErrorInfo) {
	ctx, logAction := logging.AddSubActionToContext(ctx, fmt.Sprintf(
		"Tofa: Refreshing Metadata for %s", utils.MediaItemInText(*item),
	), logging.LevelDebug)
	defer logAction.Complete()

	u, err := apiURL(t.Config.URL, "media", item.RatingKey, "refresh")
	if err != nil {
		logAction.SetError(logging.Error_BaseUrlParsing(err))
		return *logAction.Error
	}
	_, _, Err = makeRequest(ctx, t.Config, u.String(), "POST", nil)
	if Err.Message != "" {
		logAction.SetErrorFromInfo(Err)
		return *logAction.Error
	}
	return logging.LogErrorInfo{}
}

// AddLabelToMediaItem does nothing, as Tofa has no labels
func (t *Tofa) AddLabelToMediaItem(ctx context.Context, item models.MediaItem, selectedTypes models.SelectedTypes, applied []models.ImageFile) (Err logging.LogErrorInfo) {
	return logging.LogErrorInfo{}
}

// RateMediaItem isn't offered for Tofa
func (t *Tofa) RateMediaItem(ctx context.Context, item *models.MediaItem, rating float64) (Err logging.LogErrorInfo) {
	return logging.LogErrorInfo{Message: "Rating items isn't supported on Tofa"}
}
