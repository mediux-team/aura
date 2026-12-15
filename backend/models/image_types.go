package models

import "strings"

// ItemImageTypes are the image types of a show or movie, in the order they're applied.
// Specials are season 0 of season_poster and season_backdrop.
var ItemImageTypes = []string{"poster", "backdrop", "logo", "square_art", "thumb", "season_poster", "season_backdrop", "titlecard"}

// CollectionImageTypes are a collection's own image types, in the order they're applied
var CollectionImageTypes = []string{"collection_poster", "collection_backdrop", "collection_logo", "collection_square_art"}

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

// IsTitleImage is whether the image goes on the show or movie itself, not a season or episode
func IsTitleImage(imageType string) bool {
	switch imageType {
	case "poster", "backdrop", "logo", "square_art", "thumb":
		return true
	}
	return false
}

// MediaServerTakesImage is whether a media server type can use the image type.
// Only Plex has square art, Plex and Silo have no thumb, and Silo collections only have a poster and backdrop.
func MediaServerTakesImage(serverType, imageType string) bool {
	switch imageType {
	case "square_art", "collection_square_art":
		return serverType == "Plex"
	case "thumb":
		return serverType != "Plex" && serverType != "Silo"
	case "collection_logo":
		return serverType != "Silo"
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
