package models

import (
	"slices"
	"strings"
)

// ItemImageTypes are the image types of a show or movie, in the order they're applied.
// Specials are season 0 of season_poster and season_backdrop.
var ItemImageTypes = []string{"poster", "backdrop", "logo", "square_art", "thumb", "season_poster", "season_backdrop", "titlecard"}

// CollectionImageTypes are a collection's own image types, in the order they're applied
var CollectionImageTypes = []string{"collection_poster", "collection_backdrop", "collection_logo", "collection_square_art"}

// imageTypeNames is each item image type's name, like Square Art
var imageTypeNames = map[string]string{
	"poster":          "Poster",
	"backdrop":        "Backdrop",
	"logo":            "Logo",
	"square_art":      "Square Art",
	"thumb":           "Thumb",
	"season_poster":   "Season Posters",
	"season_backdrop": "Season Backdrops",
	"titlecard":       "Titlecards",
}

// ImageTypeName is the image type's name, like Square Art, or the type itself when it isn't an item image type
func ImageTypeName(imageType string) string {
	if name, ok := imageTypeNames[imageType]; ok {
		return name
	}
	return imageType
}

// Has is whether the image type is selected, imageType is one of ItemImageTypes
func (s SelectedTypes) Has(imageType string) bool {
	switch imageType {
	case "poster":
		return s.Poster
	case "backdrop":
		return s.Backdrop
	case "logo":
		return s.Logo
	case "square_art":
		return s.SquareArt
	case "thumb":
		return s.Thumb
	case "season_poster":
		return s.SeasonPoster
	case "season_backdrop":
		return s.SeasonBackdrop
	case "titlecard":
		return s.Titlecard
	}
	return false
}

// With is s with the image type selected too, imageType is one of ItemImageTypes
func (s SelectedTypes) With(imageType string) SelectedTypes {
	switch imageType {
	case "poster":
		s.Poster = true
	case "backdrop":
		s.Backdrop = true
	case "logo":
		s.Logo = true
	case "square_art":
		s.SquareArt = true
	case "thumb":
		s.Thumb = true
	case "season_poster":
		s.SeasonPoster = true
	case "season_backdrop":
		s.SeasonBackdrop = true
	case "titlecard":
		s.Titlecard = true
	}
	return s
}

// Without is s with the image type not selected, imageType is one of ItemImageTypes
func (s SelectedTypes) Without(imageType string) SelectedTypes {
	return s.And(SelectedTypesFrom(slices.DeleteFunc(slices.Clone(ItemImageTypes), func(t string) bool { return t == imageType })))
}

// Any is whether any image type is selected
func (s SelectedTypes) Any() bool {
	return s != SelectedTypes{}
}

// Or is the types selected in s or other
func (s SelectedTypes) Or(other SelectedTypes) SelectedTypes {
	for _, imageType := range ItemImageTypes {
		if other.Has(imageType) {
			s = s.With(imageType)
		}
	}
	return s
}

// And is the types selected in both s and other
func (s SelectedTypes) And(other SelectedTypes) SelectedTypes {
	both := SelectedTypes{}
	for _, imageType := range ItemImageTypes {
		if s.Has(imageType) && other.Has(imageType) {
			both = both.With(imageType)
		}
	}
	return both
}

// SelectedTypesFrom selects the image types named in names, like the Download Defaults
func SelectedTypesFrom(names []string) SelectedTypes {
	s := SelectedTypes{}
	for _, name := range names {
		s = s.With(name)
	}
	return s
}

// Names are the selected image types, in the order of ItemImageTypes
func (s SelectedTypes) Names() []string {
	names := []string{}
	for _, imageType := range ItemImageTypes {
		if s.Has(imageType) {
			names = append(names, imageType)
		}
	}
	return names
}

// MissingTypes are the image types selected on a saved set that no saved set has an image of yet
func MissingTypes(sets []DBSavedSet) SelectedTypes {
	missing := SelectedTypes{}
	for _, set := range sets {
		missing = missing.Or(set.SelectedTypes)
	}
	for _, set := range sets {
		for _, imageType := range set.ImageTypes {
			missing = missing.Without(imageType)
		}
	}
	return missing
}

// MissingTypesFor are the image types the item's saved sets still wait on: the types a saved set selects, and the
// Download Defaults no saved set selects, that no saved set has an image of. Only types the media server takes count.
// An item with no saved sets is missing nothing.
func MissingTypesFor(itemType string, sets []DBSavedSet, defaults SelectedTypes, serverType string) SelectedTypes {
	if len(sets) == 0 {
		return SelectedTypes{}
	}
	wanted := defaults.ForSetType(itemType)
	for _, set := range sets {
		wanted = wanted.Or(set.SelectedTypes)
	}
	for _, set := range sets {
		for _, imageType := range set.ImageTypes {
			wanted = wanted.Without(imageType)
		}
	}
	if serverType != "" {
		for _, imageType := range wanted.Names() {
			if !MediaServerTakesImage(serverType, imageType) {
				wanted = wanted.Without(imageType)
			}
		}
	}
	return wanted
}

// IsTitleImage is whether the image goes on the show or movie itself, not a season or episode
func IsTitleImage(imageType string) bool {
	switch imageType {
	case "poster", "backdrop", "logo", "square_art", "thumb":
		return true
	}
	return false
}

// MediaServerTakesImage is whether a media server type can use the image type.
// Only Plex has square art, Plex, Silo and Tofa have no thumb, Tofa has no season backdrops,
// and Silo and Tofa collections only have a poster and backdrop.
func MediaServerTakesImage(serverType, imageType string) bool {
	switch imageType {
	case "square_art", "collection_square_art":
		return serverType == "Plex"
	case "thumb":
		return serverType != "Plex" && serverType != "Silo" && serverType != "Tofa"
	case "season_backdrop":
		return serverType != "Tofa"
	case "collection_logo":
		return serverType != "Silo" && serverType != "Tofa"
	}
	return true
}

// Labels are the labels and tags for the selected types, like aura-poster and aura-square-art
func (s SelectedTypes) Labels() []string {
	labels := []string{}
	for _, imageType := range s.Names() {
		labels = append(labels, "aura-"+strings.ReplaceAll(imageType, "_", "-"))
	}
	return labels
}
