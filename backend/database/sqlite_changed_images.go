package database

import (
	"aura/config"
	"aura/logging"
	"aura/models"
	"context"
	"time"
)

// A saved standalone image is in the changed image's spot
const changedImageIsAsset = `EXISTS (
    SELECT 1 FROM SavedAssets sa
    WHERE sa.tmdb_id = ai.tmdb_id AND sa.library_title = ai.library_title AND sa.edition = ai.edition
      AND sa.image_type = ai.image_type AND sa.season_number = ai.season_number AND sa.episode_number = ai.episode_number
)`

// A saved set has a selected image for the changed image's spot
const changedImageIsInSet = `EXISTS (
    SELECT 1 FROM SavedItems si
    JOIN ImageFiles im ON im.poster_set_id = si.poster_set_id AND im.item_tmdb_id = si.tmdb_id
    WHERE si.tmdb_id = ai.tmdb_id AND si.library_title = ai.library_title AND si.edition = ai.edition
      AND im.image_type = ai.image_type AND COALESCE(im.image_season_number, -1) = ai.season_number
      AND COALESCE(im.image_episode_number, -1) = ai.episode_number AND ` + savedImageSelected + `
)`

// ItemChangedImage is a changed image with the saved item it's for
type ItemChangedImage struct {
	TMDB_ID      string
	LibraryTitle string
	Edition      string
	Standalone   bool // A saved standalone image has the spot, not a set
	models.ChangedImage
}

// SavedItemKey is a saved item's TMDB ID, library and edition
type SavedItemKey struct {
	TMDB_ID, LibraryTitle, Edition string
}

// Key is the saved item the image is for
func (c ItemChangedImage) Key() SavedItemKey {
	return SavedItemKey{c.TMDB_ID, c.LibraryTitle, c.Edition}
}

// checkedServers is the media servers whose changed images count, by ID. A media server that's turned off isn't checked.
func checkedServers() (ids []any, servers map[string]config.Config_MediaServer) {
	servers = map[string]config.Config_MediaServer{}
	if !config.AppliesImages() {
		return nil, servers
	}
	for _, server := range config.Current.Clone().MediaServers {
		if server.Enabled {
			ids = append(ids, server.ID)
			servers[server.ID] = server
		}
	}
	return ids, servers
}

// ListChangedImages is every saved image that a media server now shows a different image for, by item and spot
func ListChangedImages(ctx context.Context) ([]ItemChangedImage, logging.LogErrorInfo) {
	serverIDs, servers := checkedServers()
	if len(serverIDs) == 0 {
		return []ItemChangedImage{}, logging.LogErrorInfo{}
	}
	conn, _, Err := GetDBConnection(ctx)
	if Err.Message != "" {
		return nil, Err
	}
	rows, err := conn.QueryContext(ctx, `
SELECT tmdb_id, library_title, edition, image_type, season_number, episode_number, server_id, changed_at, standalone
FROM (
    SELECT ai.*, `+changedImageIsAsset+` AS standalone, `+changedImageIsInSet+` AS in_set
    FROM AppliedImages ai
    WHERE ai.changed_at > 0 AND ai.server_id IN (`+placeholders(len(serverIDs))+`)
)
WHERE standalone OR in_set
ORDER BY tmdb_id, library_title, edition, image_type, season_number, episode_number, server_id;`, serverIDs...)
	if err != nil {
		return nil, dbError(ctx, "Getting the changed images", "Failed to get the changed images", err)
	}
	defer rows.Close()
	images := []ItemChangedImage{}
	for rows.Next() {
		var image ItemChangedImage
		var season, episode int
		var changedAt int64
		if err := rows.Scan(&image.TMDB_ID, &image.LibraryTitle, &image.Edition, &image.Type, &season, &episode, &image.ServerID,
			&changedAt, &image.Standalone); err != nil {
			return nil, dbError(ctx, "Reading a changed image", "Failed to read a changed image", err)
		}
		image.SeasonNumber, image.EpisodeNumber = spotPointer(season), spotPointer(episode)
		image.ServerName, image.ServerType = servers[image.ServerID].Name, servers[image.ServerID].Type
		image.ChangedAt = time.Unix(changedAt, 0).UTC()
		images = append(images, image)
	}
	if err := rows.Err(); err != nil {
		return nil, dbError(ctx, "Reading the changed images", "Failed to read the changed images", err)
	}
	return images, logging.LogErrorInfo{}
}

// KeepChangedImages accepts the images the media servers show now, so they no longer count as changed until they change again
func KeepChangedImages(ctx context.Context, images []ItemChangedImage) logging.LogErrorInfo {
	if len(images) == 0 {
		return logging.LogErrorInfo{}
	}
	conn, _, Err := GetDBConnection(ctx)
	if Err.Message != "" {
		return Err
	}
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return dbError(ctx, "Keeping the current images", "Failed to keep the current images", err)
	}
	defer func() { _ = tx.Rollback() }()
	for _, image := range images {
		// The saved picture's hash is for the image that was replaced
		if _, err := tx.ExecContext(ctx, `
UPDATE AppliedImages SET server_image_id = changed_to, picture_hash = '', changed_at = 0, changed_to = ''
WHERE tmdb_id = ? AND library_title = ? AND edition = ? AND image_type = ? AND season_number = ? AND episode_number = ? AND server_id = ?
    AND changed_at > 0 AND changed_to != '';`, image.TMDB_ID, image.LibraryTitle, image.Edition, image.Type,
			spotNumber(image.SeasonNumber), spotNumber(image.EpisodeNumber), image.ServerID); err != nil {
			return dbError(ctx, "Keeping a current image", "Failed to keep a current image", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return dbError(ctx, "Keeping the current images", "Failed to keep the current images", err)
	}
	return logging.LogErrorInfo{}
}
