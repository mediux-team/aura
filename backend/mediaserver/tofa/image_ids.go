package tofa

import (
	"aura/logging"
	"aura/models"
	"aura/utils"
	"context"
	"fmt"
)

// GetImageIDs is the path of the image Tofa has in the place of each image, by image spot. It's a new path for each upload.
// Images that couldn't be read are left out.
func (t *Tofa) GetImageIDs(ctx context.Context, item models.MediaItem, images []models.ImageFile) (ids map[string]models.ServerImage, Err logging.LogErrorInfo) {
	ctx, logAction := logging.AddSubActionToContext(ctx, fmt.Sprintf("Tofa: Getting the Image IDs of %s", utils.MediaItemInText(item)), logging.LevelDebug)
	defer logAction.Complete()
	ids = map[string]models.ServerImage{}

	// One response has the show, its seasons and its episodes
	media, Err := getMedia(ctx, t.Config, item.RatingKey)
	if Err.Message != "" {
		logAction.SetErrorFromInfo(Err)
		return ids, *logAction.Error
	}
	for _, image := range images {
		if imagePath := imagePathInMedia(media, image); imagePath != "" {
			ids[models.ImageSpot(image)] = models.ServerImage{ID: imagePath}
		}
	}
	logAction.AppendResult("images", len(ids))
	return ids, logging.LogErrorInfo{}
}

// GetImageFile is the file of the image, which its ID is the path of
func (t *Tofa) GetImageFile(ctx context.Context, _, _, imageID string) ([]byte, logging.LogErrorInfo) {
	return getCachedImage(ctx, t.Config, imageID)
}

func imagePathInMedia(media TofaMedia, image models.ImageFile) string {
	switch image.Type {
	case "poster":
		return media.PosterPath
	case "backdrop":
		return media.BackdropPath
	case "logo":
		return media.LogoPath
	}
	if image.SeasonNumber == nil {
		return ""
	}
	for _, season := range media.Seasons {
		if season.SeasonNumber != *image.SeasonNumber {
			continue
		}
		if image.Type == "season_poster" {
			return season.PosterPath
		}
		for _, episode := range season.Episodes {
			if image.Type == "titlecard" && image.EpisodeNumber != nil && episode.EpisodeNumber == *image.EpisodeNumber {
				return episode.StillPath
			}
		}
	}
	return ""
}
