package mediux

import (
	"aura/logging"
	"aura/models"
	"context"
	"fmt"
)

// GetSetCover is the image to show for a Show or Movie Set: its poster, else its backdrop,
// a season poster, a season backdrop, a titlecard, its square art, its logo or its thumb. nil when the Set has no images.
// A Movie Set turned into a Collection Set falls back to the collection's own images last.
func GetSetCover(ctx context.Context, setType string, setID string) (*models.ImageFile, logging.LogErrorInfo) {
	family := map[string]string{"show": "show-set", "movie": "movie-set"}[setType]
	if family == "" {
		return nil, logging.LogErrorInfo{Message: fmt.Sprintf("'%s' sets have no cover", setType)}
	}
	set, Err := getAPISet(ctx, family, setID)
	if Err.Message != "" {
		return nil, Err
	}
	var images []models.ImageFile
	switch {
	case setType == "show" && set.Show != nil:
		images = showImages(ctx, *set.Show)
	case setType == "movie" && set.Movie != nil:
		images = movieImages(ctx, *set.Movie)
	case setType == "movie" && isConvertedToCollectionSet(set) && set.Collection != nil:
		// A movie set turned into a collection set, its movies' images then the collection's own
		for _, movie := range set.Collection.Movies {
			images = append(images, movieImages(ctx, movie)...)
		}
		images = append(images, collectionImages(ctx, *set.Collection)...)
	}
	for _, imageType := range []string{"poster", "backdrop", "season_poster", "season_backdrop", "titlecard", "square_art", "logo", "thumb", "collection_poster", "collection_backdrop"} {
		for _, image := range images {
			if image.Type == imageType {
				return &image, logging.LogErrorInfo{}
			}
		}
	}
	return nil, logging.LogErrorInfo{}
}
