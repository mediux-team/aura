package mediaserver

import (
	"aura/cache"
	"aura/config"
	"aura/logging"
	"aura/models"
	"context"
	"fmt"
	"slices"
)

// GetCurrentImage is the image a media server shows now in the place of an item's image. The item is the main media server's.
func GetCurrentImage(ctx context.Context, serverID, tmdbID, libraryTitle, edition string, image models.ImageFile) ([]byte, logging.LogErrorInfo) {
	current := config.Current.Clone()
	i := slices.IndexFunc(current.MediaServers, func(server config.Config_MediaServer) bool { return server.ID == serverID && server.Enabled })
	if i < 0 {
		return nil, logging.LogErrorInfo{Message: "Media server not found", Help: "It may be turned off or removed in Settings"}
	}
	server := current.MediaServers[i]
	cached, found := cache.LibraryStore.GetMediaItemFromSectionByTMDBIDAndEdition(libraryTitle, tmdbID, edition)
	if !found || cached == nil {
		return nil, logging.LogErrorInfo{Message: "Media item not found", Help: "The libraries may still be loading"}
	}
	item := *cached

	isMain := server.ID == current.MainMediaServer
	if isMain {
		// Only the main media server's own settings have its User ID
		server = current.MediaServer
	}
	msClient, Err := newOtherMediaServerClient(&server)
	if Err.Message != "" {
		return nil, Err
	}
	switch {
	case !isMain:
		if item, found, Err = FindMediaItemOnMediaServer(ctx, server, item); Err.Message != "" {
			return nil, Err
		}
	case image.SeasonNumber != nil:
		// The library cache may not have the seasons
		found, Err = msClient.GetMediaItemDetails(ctx, &item)
		if Err.Message != "" {
			return nil, Err
		}
	}
	if !found {
		return nil, logging.LogErrorInfo{Message: fmt.Sprintf("Media item not found on %s", server.Name)}
	}

	ratingKey, imageType := imagePlace(item, image)
	if ratingKey == "" {
		return nil, logging.LogErrorInfo{Message: fmt.Sprintf("Season or episode not found on %s", server.Name)}
	}
	return msClient.GetMediaItemImage(ctx, &item, ratingKey, imageType)
}

// imagePlace is the item, season or episode an image is for, and its type there. ratingKey is empty when the item doesn't have it.
func imagePlace(item models.MediaItem, image models.ImageFile) (ratingKey, imageType string) {
	switch image.Type {
	case "season_poster", "season_backdrop", "titlecard":
	default:
		return item.RatingKey, image.Type
	}
	if item.Series == nil || image.SeasonNumber == nil {
		return "", ""
	}
	for _, season := range item.Series.Seasons {
		if season.SeasonNumber != *image.SeasonNumber {
			continue
		}
		if image.Type != "titlecard" {
			return season.RatingKey, listedImageType(image.Type)
		}
		for _, episode := range season.Episodes {
			if image.EpisodeNumber != nil && episode.EpisodeNumber == *image.EpisodeNumber {
				return episode.RatingKey, "thumb"
			}
		}
	}
	return "", ""
}
