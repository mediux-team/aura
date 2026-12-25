package models

// ServerImage is the image a media server shows for an item, season or episode
type ServerImage struct {
	ID          string // The media server's own ID for the image, it changes when the image does
	PictureHash string // SHA-1 of the image file, empty when the media server doesn't give it
}

// ListedImages is what a media server's library list says about the images of a movie, show, season or episode
type ListedImages struct {
	TitleKey      string            // The rating key of the movie or show
	SeasonNumber  int               // -1 for a movie or show
	EpisodeNumber int               // -1 when it isn't an episode
	RatingKey     string            // Its own rating key
	UpdatedAt     int64             // When Plex last updated it. Its image IDs have to be asked for, IDs is nil.
	HasOverlay    bool              // Kometa added an overlay to its image
	IDs           map[string]string // The ID of the image it shows, by image type. Seasons and episodes use poster and backdrop.
}
