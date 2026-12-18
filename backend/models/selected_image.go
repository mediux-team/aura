package models

import (
	"cmp"
	"math"
	"slices"
)

// IsKnownImageType reports whether aura knows how to apply an image of this type
func IsKnownImageType(imageType string) bool {
	switch imageType {
	case "poster", "backdrop", "logo", "square_art", "thumb", "season_poster", "season_backdrop", "titlecard":
		return true
	}
	return false
}

// ImageIsSelected reports whether an image of a saved set should be applied to the item.
// The image type must be selected, and the item must have the season or episode the image is for.
func ImageIsSelected(item MediaItem, selected SelectedTypes, image ImageFile) bool {
	switch image.Type {
	case "poster":
		return selected.Poster
	case "backdrop":
		return selected.Backdrop
	case "logo":
		return selected.Logo
	case "square_art":
		return selected.SquareArt
	case "thumb":
		return selected.Thumb
	case "season_poster", "season_backdrop":
		if image.SeasonNumber == nil || !itemHasSeason(item, *image.SeasonNumber) {
			return false
		}
		return selected.Has(image.Type)
	case "titlecard":
		return itemHasEpisode(item, image.SeasonNumber, image.EpisodeNumber) && selected.Titlecard
	}
	return false
}

// TypesWithImages are the image types the set has an image of for the item.
// Without the item's seasons, any season image or titlecard counts.
func TypesWithImages(item MediaItem, images []ImageFile) SelectedTypes {
	has := SelectedTypes{}
	for _, image := range images {
		if ImageIsForItem(item, image) {
			has = has.With(image.Type)
		}
	}
	return has
}

// ImageIsForItem is whether the set's image is one of the item's: not another movie's in a collection set, and for a
// season or episode the item has. Without the item's seasons, any season image or titlecard counts.
func ImageIsForItem(item MediaItem, image ImageFile) bool {
	if image.ItemTMDB_ID != "" && image.ItemTMDB_ID != item.TMDB_ID {
		return false
	}
	return ImageIsSelected(item, SelectedTypesFrom(ItemImageTypes), image) || (item.Series == nil && IsKnownImageType(image.Type))
}

func itemHasSeason(item MediaItem, seasonNumber int) bool {
	if item.Series == nil {
		return false
	}
	for _, season := range item.Series.Seasons {
		if season.SeasonNumber == seasonNumber {
			return true
		}
	}
	return false
}

// itemHasEpisode reports whether the item has the episode. A missing season or episode number matches any
func itemHasEpisode(item MediaItem, seasonNumber, episodeNumber *int) bool {
	if item.Series == nil {
		return false
	}
	for _, season := range item.Series.Seasons {
		if seasonNumber != nil && *seasonNumber != season.SeasonNumber {
			continue
		}
		for _, episode := range season.Episodes {
			if episodeNumber != nil && *episodeNumber != episode.EpisodeNumber {
				continue
			}
			return true
		}
	}
	return false
}

// SortImagesForApply returns the images in the order they are applied: the title's own images,
// then each season's poster and backdrop followed by its titlecards by episode. Specials come after the other seasons.
func SortImagesForApply(images []ImageFile) []ImageFile {
	sorted := slices.Clone(images)
	slices.SortStableFunc(sorted, func(a, b ImageFile) int {
		return cmp.Or(
			cmp.Compare(imageTypeRank(a), imageTypeRank(b)),
			cmp.Compare(seasonRank(a), seasonRank(b)),
			cmp.Compare(seasonImageRank(a), seasonImageRank(b)),
			cmp.Compare(numberOrZero(a.EpisodeNumber), numberOrZero(b.EpisodeNumber)),
		)
	})
	return sorted
}

// imageTypeRank puts the title's own images first, in the order of ItemImageTypes, then the season images
func imageTypeRank(image ImageFile) int {
	switch image.Type {
	case "season_poster", "season_backdrop", "titlecard":
		return len(ItemImageTypes)
	}
	if i := slices.Index(ItemImageTypes, image.Type); i != -1 {
		return i
	}
	return len(ItemImageTypes) + 1
}

// seasonRank orders the seasons, with specials after the other seasons
func seasonRank(image ImageFile) int {
	if image.SeasonNumber == nil {
		return 0
	}
	if *image.SeasonNumber == 0 {
		return math.MaxInt
	}
	return *image.SeasonNumber
}

// seasonImageRank puts a season's poster, then its backdrop, before its titlecards
func seasonImageRank(image ImageFile) int {
	switch image.Type {
	case "season_poster":
		return 0
	case "season_backdrop":
		return 1
	}
	return 2
}

func numberOrZero(n *int) int {
	if n == nil {
		return 0
	}
	return *n
}
