package mediux

import (
	"aura/logging"
	"aura/models"
	"context"
	"fmt"
)

// GetSetCover is the image to show for a Show or Movie Set: its poster, else its backdrop,
// a season poster, a season backdrop, a titlecard, its square art, its logo or its thumb. nil when the Set has no images.
func GetSetCover(ctx context.Context, setType string, setID string) (*models.ImageFile, logging.LogErrorInfo) {
	family := map[string]string{"show": "show-set", "movie": "movie-set"}[setType]
	if family == "" {
		return nil, logging.LogErrorInfo{Message: fmt.Sprintf("'%s' sets have no cover", setType)}
	}
	set, Err := getAPISet(ctx, family, setID)
	if Err.Message != "" {
		return nil, Err
	}
	entity := set.Show
	if setType == "movie" {
		entity = set.Movie
	}
	if entity == nil {
		return nil, logging.LogErrorInfo{}
	}

	images := movieImages(ctx, *entity)
	if setType == "show" {
		images = showImages(ctx, *entity)
	}
	for _, imageType := range []string{"poster", "backdrop", "season_poster", "season_backdrop", "titlecard", "square_art", "logo", "thumb"} {
		for _, image := range images {
			if image.Type == imageType {
				return &image, logging.LogErrorInfo{}
			}
		}
	}
	return nil, logging.LogErrorInfo{}
}
