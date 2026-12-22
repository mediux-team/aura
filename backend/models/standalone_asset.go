package models

import (
	"strconv"
	"time"
)

// StandaloneAsset is a MediUX image that isn't in a set, for one spot of a title
type StandaloneAsset struct {
	ImageFile
	Creator string    `json:"creator"`
	Created time.Time `json:"created"` // When the creator uploaded it
}

// SavedAsset is a standalone image saved for one spot of an item. Set downloads don't change it.
type SavedAsset struct {
	StandaloneAsset
	RowID          int64      `json:"row_id"`
	TMDB_ID        string     `json:"tmdb_id"`
	LibraryTitle   string     `json:"library_title"`
	Edition        string     `json:"edition"`
	ItemType       string     `json:"item_type"` // movie or show
	ItemTitle      string     `json:"item_title"`
	ItemYear       int        `json:"item_year"`
	AutoDownload   bool       `json:"auto_download"`
	LastDownloaded time.Time  `json:"last_downloaded"`
	Removed        bool       `json:"removed"`              // MediUX no longer has it, the applied image is kept
	MediaItem      *MediaItem `json:"media_item,omitempty"` // The item on the media server, when it's found
}

// SavedSetImage is the spot of an item that an image of one of its saved sets is for
type SavedSetImage struct {
	SetID         string `json:"set_id"`
	SetType       string `json:"set_type"` // show, movie or collection
	Creator       string `json:"creator"`
	Type          string `json:"type"`
	SeasonNumber  *int   `json:"season_number,omitempty"`
	EpisodeNumber *int   `json:"episode_number,omitempty"`
}

// QueuedAsset is a standalone image for a Download Queue job to download, and why
type QueuedAsset struct {
	StandaloneAsset
	AutoDownload bool   `json:"auto_download"`
	ReasonTitle  string `json:"reason_title,omitempty"`
	Reason       string `json:"reason,omitempty"`
}

// ImageSpot is the place an image is for on an item, like season 2's poster or S01E03's titlecard
func ImageSpot(image ImageFile) string {
	return image.Type + "|" + spotNumber(image.SeasonNumber) + "|" + spotNumber(image.EpisodeNumber)
}

func spotNumber(n *int) string {
	if n == nil {
		return "-"
	}
	return strconv.Itoa(*n)
}

// AssetSpots is each saved asset by its spot
func AssetSpots(assets []SavedAsset) map[string]SavedAsset {
	spots := map[string]SavedAsset{}
	for _, asset := range assets {
		spots[ImageSpot(asset.ImageFile)] = asset
	}
	return spots
}
