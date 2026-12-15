package downloadqueue

import (
	"aura/models"
)

// ItemError is why an item can't go in the Download Queue
type ItemError struct {
	Message string
	Help    string
}

func (e *ItemError) Error() string { return e.Message }

// ValidateItem checks that an item has what the Download Queue needs
func ValidateItem(item models.DBSavedItem) *ItemError {
	// Only collection images, applied to their media server collection
	if item.IsCollectionOnly() {
		collection := item.CollectionImages.Collection
		if collection.RatingKey == "" || collection.LibraryTitle == "" {
			return &ItemError{"Invalid collection", "Ensure that the collection has a rating key and library"}
		}
		return nil
	}
	// Items with sets need their media item
	if item.MediaItem.Title == "" || item.MediaItem.LibraryTitle == "" || item.MediaItem.TMDB_ID == "" || item.MediaItem.RatingKey == "" {
		return &ItemError{"Invalid Save Item structure", "Ensure that the request body contains a valid Save Item with all required fields"}
	}
	// Make sure there is at least one Poster Set, standalone image, or collection images to apply
	if len(item.PosterSets) == 0 && len(item.Assets) == 0 && !item.HasCollectionImages() {
		return &ItemError{"Invalid Save Item structure - No Poster Sets", "Ensure that the Media Item contains at least one Poster Set"}
	}
	// Make sure that each Poster Set has a Set ID
	for _, posterSet := range item.PosterSets {
		if posterSet.ID == "" {
			return &ItemError{"Invalid Save Item structure - Poster Set missing Set ID", "Ensure that each Poster Set in the Media Item contains a valid Set ID"}
		}
	}
	// Each standalone image is for a known type, and only one is saved for each spot
	spots := map[string]bool{}
	for _, asset := range item.Assets {
		if asset.ID == "" || !models.IsKnownImageType(asset.Type) {
			return &ItemError{"Invalid Save Item structure - Invalid standalone image", "Ensure that each standalone image has an ID and an image type"}
		}
		spot := models.ImageSpot(asset.ImageFile)
		if spots[spot] {
			return &ItemError{"Two standalone images for the same spot", "Only one standalone image can be saved for each spot, like the poster or Season 2's poster"}
		}
		spots[spot] = true
	}
	return nil
}
