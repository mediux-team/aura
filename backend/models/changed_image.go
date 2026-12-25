package models

import "time"

// ChangedImage is a saved image that a media server now shows a different image for
type ChangedImage struct {
	Type          string    `json:"type"`
	SeasonNumber  *int      `json:"season_number,omitempty"`
	EpisodeNumber *int      `json:"episode_number,omitempty"`
	ServerID      string    `json:"server_id"`
	ServerName    string    `json:"server_name"`
	ServerType    string    `json:"server_type"` // Plex, Emby, Jellyfin, Silo or Tofa
	ChangedAt     time.Time `json:"changed_at"`  // When aura found the different image
}

// Spot is the place on the item the image is for
func (c ChangedImage) Spot() string {
	return ImageSpot(ImageFile{Type: c.Type, SeasonNumber: c.SeasonNumber, EpisodeNumber: c.EpisodeNumber})
}
