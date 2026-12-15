package models

// ImageDownloadResult captures the outcome of downloading a single image
// during download queue processing, for persistence into download history.
type ImageDownloadResult struct {
	ImageType     string `json:"image_type"`
	SeasonNumber  *int   `json:"season_number,omitempty"`
	EpisodeNumber *int   `json:"episode_number,omitempty"`
	Success       bool   `json:"success"`
	FailureReason string `json:"failure_reason,omitempty"`
	SavedOnly     bool   `json:"saved_only,omitempty"` // Saved next to your media without applying it, as Apply Images to Media Server is off
}
