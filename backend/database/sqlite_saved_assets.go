package database

import (
	"aura/logging"
	"aura/models"
	"context"
	"database/sql"
	"strings"
	"time"
)

// savedAssetsTableSQL creates the table of saved standalone images, one per spot of an item
const savedAssetsTableSQL = `
CREATE TABLE IF NOT EXISTS SavedAssets (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    tmdb_id TEXT NOT NULL,
    library_title TEXT NOT NULL,
    edition TEXT NOT NULL DEFAULT '',
    item_type TEXT NOT NULL,
    item_title TEXT NOT NULL DEFAULT '',
    item_year INTEGER NOT NULL DEFAULT 0,
    asset_id TEXT NOT NULL,
    image_type TEXT NOT NULL ` + imageFileTypes + `,
    season_number INTEGER NOT NULL DEFAULT -1,
    episode_number INTEGER NOT NULL DEFAULT -1,
    episode_title TEXT NOT NULL DEFAULT '',
    creator TEXT NOT NULL DEFAULT '',
    extension TEXT NOT NULL DEFAULT '',
    file_size INTEGER NOT NULL DEFAULT 0,
    width INTEGER NOT NULL DEFAULT 0,
    height INTEGER NOT NULL DEFAULT 0,
    language TEXT NOT NULL DEFAULT '',
    modified TIMESTAMP NOT NULL,
    created TIMESTAMP NOT NULL,
    auto_download INTEGER NOT NULL DEFAULT 1 CHECK (auto_download IN (0,1)),
    last_downloaded TIMESTAMP NOT NULL,
    removed INTEGER NOT NULL DEFAULT 0 CHECK (removed IN (0,1)),
    UNIQUE (tmdb_id, library_title, edition, image_type, season_number, episode_number)
);
CREATE INDEX IF NOT EXISTS idx_savedassets_asset ON SavedAssets(asset_id);`

func v30_CreateSavedAssetsTable(ctx context.Context, conn *sql.DB) (Err logging.LogErrorInfo) {
	ctx, logAction := logging.AddSubActionToContext(ctx, "Creating SavedAssets Table", logging.LevelTrace)
	defer logAction.Complete()
	if _, err := conn.ExecContext(ctx, savedAssetsTableSQL); err != nil {
		logAction.SetError("Failed to create the SavedAssets table", err.Error(), nil)
		return *logAction.Error
	}
	return logging.LogErrorInfo{}
}

// CreateSavedAssetsTable is for the v29 to v30 migration
func CreateSavedAssetsTable(ctx context.Context) logging.LogErrorInfo {
	conn, _, Err := GetDBConnection(ctx)
	if Err.Message != "" {
		return Err
	}
	return v30_CreateSavedAssetsTable(ctx, conn)
}

const savedAssetColumns = `id, tmdb_id, library_title, edition, item_type, item_title, item_year, asset_id, image_type, season_number,
	episode_number, episode_title, creator, extension, file_size, width, height, language, modified, created, auto_download,
	last_downloaded, removed`

// SavedAssetsFilter picks the saved standalone images to list, every one when empty
type SavedAssetsFilter struct {
	TMDB_ID      string
	LibraryTitle string
	Edition      *string // nil for every edition
	AutoDownload bool    // Only those with Auto Download on
}

// spotNumber is a season or episode number as it's saved, -1 when there's none
func spotNumber(n *int) int {
	if n == nil {
		return -1
	}
	return *n
}

func spotPointer(n int) *int {
	if n < 0 {
		return nil
	}
	return &n
}

// SaveAsset saves a standalone image that was applied to the item. It replaces what was saved for the same spot.
func SaveAsset(ctx context.Context, item models.MediaItem, asset models.QueuedAsset, downloaded time.Time) logging.LogErrorInfo {
	conn, _, Err := GetDBConnection(ctx)
	if Err.Message != "" {
		return Err
	}
	if downloaded.IsZero() {
		downloaded = time.Now()
	}
	created := asset.Created
	if created.IsZero() {
		created = asset.Modified
	}
	_, err := conn.ExecContext(ctx, `
INSERT INTO SavedAssets (tmdb_id, library_title, edition, item_type, item_title, item_year, asset_id, image_type, season_number,
    episode_number, episode_title, creator, extension, file_size, width, height, language, modified, created, auto_download, last_downloaded, removed)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0)
ON CONFLICT(tmdb_id, library_title, edition, image_type, season_number, episode_number) DO UPDATE SET
    item_type = excluded.item_type, item_title = excluded.item_title, item_year = excluded.item_year, asset_id = excluded.asset_id,
    episode_title = excluded.episode_title, creator = excluded.creator, extension = excluded.extension, file_size = excluded.file_size,
    width = excluded.width, height = excluded.height, language = excluded.language, modified = excluded.modified, created = excluded.created,
    auto_download = excluded.auto_download, last_downloaded = excluded.last_downloaded, removed = 0;`,
		item.TMDB_ID, item.LibraryTitle, item.Edition, item.Type, item.Title, item.Year, asset.ID, asset.Type, spotNumber(asset.SeasonNumber),
		spotNumber(asset.EpisodeNumber), asset.Title, asset.Creator, asset.Extension, asset.FileSize, asset.Width, asset.Height, asset.Language,
		asset.Modified.UTC(), created.UTC(), asset.AutoDownload, downloaded.UTC())
	if err != nil {
		return logging.LogErrorInfo{Message: "Failed to save the standalone image", Detail: map[string]any{"error": err.Error(), "asset_id": asset.ID}}
	}
	return logging.LogErrorInfo{}
}

// ListSavedAssets is the saved standalone images, by item and spot
func ListSavedAssets(ctx context.Context, filter SavedAssetsFilter) ([]models.SavedAsset, logging.LogErrorInfo) {
	conn, _, Err := GetDBConnection(ctx)
	if Err.Message != "" {
		return nil, Err
	}
	where := []string{"1 = 1"}
	args := []any{}
	if filter.TMDB_ID != "" {
		where = append(where, "tmdb_id = ?")
		args = append(args, filter.TMDB_ID)
	}
	if filter.LibraryTitle != "" {
		where = append(where, "library_title = ?")
		args = append(args, filter.LibraryTitle)
	}
	if filter.Edition != nil {
		where = append(where, "edition = ?")
		args = append(args, *filter.Edition)
	}
	if filter.AutoDownload {
		where = append(where, "auto_download = 1")
	}
	rows, err := conn.QueryContext(ctx, `SELECT `+savedAssetColumns+` FROM SavedAssets WHERE `+strings.Join(where, " AND ")+`
ORDER BY item_title, library_title, edition, image_type, season_number, episode_number;`, args...)
	if err != nil {
		return nil, logging.LogErrorInfo{Message: "Failed to get the saved standalone images", Detail: map[string]any{"error": err.Error()}}
	}
	defer rows.Close()
	saved := []models.SavedAsset{}
	for rows.Next() {
		var a models.SavedAsset
		var season, episode int
		if err := rows.Scan(&a.RowID, &a.TMDB_ID, &a.LibraryTitle, &a.Edition, &a.ItemType, &a.ItemTitle, &a.ItemYear, &a.ID, &a.Type, &season,
			&episode, &a.Title, &a.Creator, &a.Extension, &a.FileSize, &a.Width, &a.Height, &a.Language, &a.Modified, &a.Created,
			&a.AutoDownload, &a.LastDownloaded, &a.Removed); err != nil {
			return nil, logging.LogErrorInfo{Message: "Failed to read a saved standalone image", Detail: map[string]any{"error": err.Error()}}
		}
		a.SeasonNumber = spotPointer(season)
		a.EpisodeNumber = spotPointer(episode)
		a.ItemTMDB_ID = a.TMDB_ID
		saved = append(saved, a)
	}
	return saved, logging.LogErrorInfo{}
}

// ListSavedSetImages is the spots an item's saved sets have an image for, of the types selected, the last downloaded set last
func ListSavedSetImages(ctx context.Context, tmdbID, libraryTitle, edition string) ([]models.SavedSetImage, logging.LogErrorInfo) {
	conn, _, Err := GetDBConnection(ctx)
	if Err.Message != "" {
		return nil, Err
	}
	rows, err := conn.QueryContext(ctx, `
SELECT ps.set_id, ps.type, ps.creator, im.image_type, im.image_season_number, im.image_episode_number
FROM SavedItems si
JOIN PosterSets ps ON ps.id = si.poster_set_id
JOIN ImageFiles im ON im.poster_set_id = si.poster_set_id AND im.item_tmdb_id = si.tmdb_id
WHERE si.tmdb_id = ? AND si.library_title = ? AND si.edition = ?
  AND `+savedImageSelected+`
  AND `+savedImageAvailable+`
ORDER BY julianday(si.last_downloaded), im.image_type, im.image_season_number, im.image_episode_number;`, tmdbID, libraryTitle, edition)
	if err != nil {
		return nil, logging.LogErrorInfo{Message: "Failed to get the images of the saved sets", Detail: map[string]any{"error": err.Error()}}
	}
	defer rows.Close()
	images := []models.SavedSetImage{}
	for rows.Next() {
		var image models.SavedSetImage
		if err := rows.Scan(&image.SetID, &image.SetType, &image.Creator, &image.Type, &image.SeasonNumber, &image.EpisodeNumber); err != nil {
			return nil, logging.LogErrorInfo{Message: "Failed to read an image of a saved set", Detail: map[string]any{"error": err.Error()}}
		}
		images = append(images, image)
	}
	if err := rows.Err(); err != nil {
		return nil, logging.LogErrorInfo{Message: "Failed to read the images of the saved sets", Detail: map[string]any{"error": err.Error()}}
	}
	return images, logging.LogErrorInfo{}
}

// execSavedAssets runs a change to the saved standalone images on the rows
func execSavedAssets(ctx context.Context, message, query string, rowIDs []int64, args ...any) logging.LogErrorInfo {
	if len(rowIDs) == 0 {
		return logging.LogErrorInfo{}
	}
	conn, _, Err := GetDBConnection(ctx)
	if Err.Message != "" {
		return Err
	}
	for _, id := range rowIDs {
		args = append(args, id)
	}
	if _, err := conn.ExecContext(ctx, query+` WHERE id IN (`+placeholders(len(rowIDs))+`);`, args...); err != nil {
		return logging.LogErrorInfo{Message: message, Detail: map[string]any{"error": err.Error()}}
	}
	return logging.LogErrorInfo{}
}

// SetSavedAssetsAutoDownload turns Auto Download on or off for the saved standalone images
func SetSavedAssetsAutoDownload(ctx context.Context, rowIDs []int64, on bool) logging.LogErrorInfo {
	return execSavedAssets(ctx, "Failed to change the standalone images' Auto Download", `UPDATE SavedAssets SET auto_download = ?`, rowIDs, on)
}

// MarkSavedAssetRemoved says MediUX no longer has the saved standalone image
func MarkSavedAssetRemoved(ctx context.Context, rowID int64) logging.LogErrorInfo {
	return execSavedAssets(ctx, "Failed to mark the standalone image as removed from MediUX", `UPDATE SavedAssets SET removed = 1`, []int64{rowID})
}

// DeleteSavedAssets removes the saved standalone images, the images stay applied
func DeleteSavedAssets(ctx context.Context, rowIDs []int64) logging.LogErrorInfo {
	return execSavedAssets(ctx, "Failed to remove the standalone images", `DELETE FROM SavedAssets`, rowIDs)
}
