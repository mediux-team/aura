package database

import (
	"aura/logging"
	"context"
	"database/sql"
)

// AppliedImage is the ID a media server gave a saved image, so a different one shows the image changed
type AppliedImage struct {
	TMDB_ID         string
	LibraryTitle    string // The main media server's library
	Edition         string
	ImageType       string
	SeasonNumber    *int
	EpisodeNumber   *int
	ServerID        string
	ImageID         string // The image on MediUX
	ServerImageID   string // The media server's ID for the image
	PictureHash     string // SHA-1 of the image file, empty when unknown
	ServerUpdatedAt int64  // When Plex last updated the item, 0 for other servers
	SavedAt         int64
	FromDownload    bool   // Saved after a download, not from what was already on the server
	ChangedAt       int64  // When a different image was found, 0 when it's the same
	ChangedTo       string // The ID of the different image
}

// appliedImagesTableSQL creates the table, for new installs and the v37 to v38 migration
const appliedImagesTableSQL = `
CREATE TABLE IF NOT EXISTS AppliedImages (
    tmdb_id TEXT NOT NULL,
    library_title TEXT NOT NULL,
    edition TEXT NOT NULL DEFAULT '',
    image_type TEXT NOT NULL,
    season_number INTEGER NOT NULL DEFAULT -1,
    episode_number INTEGER NOT NULL DEFAULT -1,
    server_id TEXT NOT NULL,
    image_id TEXT NOT NULL,
    server_image_id TEXT NOT NULL,
    picture_hash TEXT NOT NULL DEFAULT '',
    server_updated_at INTEGER NOT NULL DEFAULT 0,
    saved_at INTEGER NOT NULL,
    from_download INTEGER NOT NULL DEFAULT 0 CHECK (from_download IN (0,1)),
    changed_at INTEGER NOT NULL DEFAULT 0,
    changed_to TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (tmdb_id, library_title, edition, image_type, season_number, episode_number, server_id)
) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS idx_appliedimages_changed ON AppliedImages(changed_at) WHERE changed_at > 0;`

func v38_CreateAppliedImagesTable(ctx context.Context, conn *sql.DB) (Err logging.LogErrorInfo) {
	ctx, logAction := logging.AddSubActionToContext(ctx, "Creating AppliedImages Table", logging.LevelTrace)
	defer logAction.Complete()
	if _, err := conn.ExecContext(ctx, appliedImagesTableSQL); err != nil {
		logAction.SetError("Failed to create the AppliedImages table", err.Error(), nil)
		return *logAction.Error
	}
	return logging.LogErrorInfo{}
}

// CreateAppliedImagesTable is for the v37 to v38 migration
func CreateAppliedImagesTable(ctx context.Context) logging.LogErrorInfo {
	conn, _, Err := GetDBConnection(ctx)
	if Err.Message != "" {
		return Err
	}
	return v38_CreateAppliedImagesTable(ctx, conn)
}

// SaveAppliedImages saves the images' IDs, replacing what was saved for the same spots. They no longer count as changed.
func SaveAppliedImages(ctx context.Context, images []AppliedImage) logging.LogErrorInfo {
	if len(images) == 0 {
		return logging.LogErrorInfo{}
	}
	conn, _, Err := GetDBConnection(ctx)
	if Err.Message != "" {
		return Err
	}
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return dbError(ctx, "Saving the applied images", "Failed to save the applied images", err)
	}
	defer func() { _ = tx.Rollback() }()
	stmt, err := tx.PrepareContext(ctx, `
INSERT INTO AppliedImages (tmdb_id, library_title, edition, image_type, season_number, episode_number, server_id,
    image_id, server_image_id, picture_hash, server_updated_at, saved_at, from_download)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (tmdb_id, library_title, edition, image_type, season_number, episode_number, server_id) DO UPDATE SET
    image_id = excluded.image_id, server_image_id = excluded.server_image_id, picture_hash = excluded.picture_hash,
    server_updated_at = excluded.server_updated_at, saved_at = excluded.saved_at, from_download = excluded.from_download,
    changed_at = 0, changed_to = '';`)
	if err != nil {
		return dbError(ctx, "Saving the applied images", "Failed to save the applied images", err)
	}
	defer stmt.Close()
	for _, image := range images {
		if _, err := stmt.ExecContext(ctx, image.TMDB_ID, image.LibraryTitle, image.Edition, image.ImageType,
			spotNumber(image.SeasonNumber), spotNumber(image.EpisodeNumber), image.ServerID, image.ImageID, image.ServerImageID,
			image.PictureHash, image.ServerUpdatedAt, image.SavedAt, image.FromDownload); err != nil {
			return dbError(ctx, "Saving an applied image", "Failed to save an applied image", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return dbError(ctx, "Saving the applied images", "Failed to save the applied images", err)
	}
	return logging.LogErrorInfo{}
}

// DeleteAppliedImages forgets the images saved for the same spots
func DeleteAppliedImages(ctx context.Context, images []AppliedImage) logging.LogErrorInfo {
	if len(images) == 0 {
		return logging.LogErrorInfo{}
	}
	conn, _, Err := GetDBConnection(ctx)
	if Err.Message != "" {
		return Err
	}
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return dbError(ctx, "Removing the applied images", "Failed to remove the applied images", err)
	}
	defer func() { _ = tx.Rollback() }()
	for _, image := range images {
		if _, err := tx.ExecContext(ctx, `
DELETE FROM AppliedImages WHERE tmdb_id = ? AND library_title = ? AND edition = ? AND image_type = ?
    AND season_number = ? AND episode_number = ? AND server_id = ?;`, image.TMDB_ID, image.LibraryTitle, image.Edition, image.ImageType,
			spotNumber(image.SeasonNumber), spotNumber(image.EpisodeNumber), image.ServerID); err != nil {
			return dbError(ctx, "Removing an applied image", "Failed to remove an applied image", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return dbError(ctx, "Removing the applied images", "Failed to remove the applied images", err)
	}
	return logging.LogErrorInfo{}
}

// ListAppliedImages is the images saved for a media server, by item and spot
func ListAppliedImages(ctx context.Context, serverID string) ([]AppliedImage, logging.LogErrorInfo) {
	conn, _, Err := GetDBConnection(ctx)
	if Err.Message != "" {
		return nil, Err
	}
	rows, err := conn.QueryContext(ctx, `
SELECT tmdb_id, library_title, edition, image_type, season_number, episode_number, server_id, image_id, server_image_id,
    picture_hash, server_updated_at, saved_at, from_download, changed_at, changed_to
FROM AppliedImages WHERE server_id = ?
ORDER BY tmdb_id, library_title, edition, image_type, season_number, episode_number;`, serverID)
	if err != nil {
		return nil, dbError(ctx, "Getting the applied images", "Failed to get the applied images", err)
	}
	defer rows.Close()
	images := []AppliedImage{}
	for rows.Next() {
		var image AppliedImage
		var season, episode int
		if err := rows.Scan(&image.TMDB_ID, &image.LibraryTitle, &image.Edition, &image.ImageType, &season, &episode, &image.ServerID,
			&image.ImageID, &image.ServerImageID, &image.PictureHash, &image.ServerUpdatedAt, &image.SavedAt, &image.FromDownload,
			&image.ChangedAt, &image.ChangedTo); err != nil {
			return nil, dbError(ctx, "Reading an applied image", "Failed to read an applied image", err)
		}
		image.SeasonNumber = spotPointer(season)
		image.EpisodeNumber = spotPointer(episode)
		images = append(images, image)
	}
	if err := rows.Err(); err != nil {
		return nil, dbError(ctx, "Reading the applied images", "Failed to read the applied images", err)
	}
	return images, logging.LogErrorInfo{}
}

// DeleteAppliedImagesOfServer removes the images saved for a media server that was removed
func DeleteAppliedImagesOfServer(ctx context.Context, serverID string) logging.LogErrorInfo {
	conn, _, Err := GetDBConnection(ctx)
	if Err.Message != "" {
		return Err
	}
	if _, err := conn.ExecContext(ctx, `DELETE FROM AppliedImages WHERE server_id = ?;`, serverID); err != nil {
		return dbError(ctx, "Removing the applied images", "Failed to remove the applied images of the media server", err)
	}
	return logging.LogErrorInfo{}
}
