package database

import (
	"aura/logging"
	"aura/models"
	"context"
	"database/sql"
	"time"
)

// SavedImage is a selected image of a saved set, or a saved standalone image, with the item it's for
type SavedImage struct {
	Item  models.MediaItem // Its IDs, library, edition, type, title and year
	Image models.ImageFile
}

// ListSavedImages is the image saved for each spot of every saved item. A standalone image takes the place of a set's,
// and the last downloaded set of the sets before it.
func ListSavedImages(ctx context.Context) ([]SavedImage, logging.LogErrorInfo) {
	conn, _, Err := GetDBConnection(ctx)
	if Err.Message != "" {
		return nil, Err
	}
	rows, err := conn.QueryContext(ctx, `
SELECT mi.tmdb_id, mi.library_title, mi.edition, mi.rating_key, mi.type, mi.title, mi.year,
    im.image_id, im.image_type, im.image_last_updated, im.image_season_number, im.image_episode_number, im.image_extension
FROM SavedItems si
JOIN MediaItems mi ON mi.tmdb_id = si.tmdb_id AND mi.library_title = si.library_title AND mi.edition = si.edition
JOIN ImageFiles im ON im.poster_set_id = si.poster_set_id AND im.item_tmdb_id = si.tmdb_id
WHERE `+savedImageSelected+` AND `+savedImageAvailable+`
ORDER BY julianday(si.last_downloaded);`)
	if err != nil {
		return nil, dbError(ctx, "Getting the saved images", "Failed to get the saved images", err)
	}
	defer rows.Close()

	images := []SavedImage{}
	index := map[string]int{}
	add := func(saved SavedImage) {
		key := saved.Item.TMDB_ID + "|" + saved.Item.LibraryTitle + "|" + saved.Item.Edition + "|" + models.ImageSpot(saved.Image)
		if i, ok := index[key]; ok {
			images[i] = saved
			return
		}
		index[key] = len(images)
		images = append(images, saved)
	}
	for rows.Next() {
		var saved SavedImage
		var modified sql.NullTime
		var extension sql.NullString
		item, image := &saved.Item, &saved.Image
		if err := rows.Scan(&item.TMDB_ID, &item.LibraryTitle, &item.Edition, &item.RatingKey, &item.Type, &item.Title, &item.Year,
			&image.ID, &image.Type, &modified, &image.SeasonNumber, &image.EpisodeNumber, &extension); err != nil {
			return nil, dbError(ctx, "Reading a saved image", "Failed to read a saved image", err)
		}
		image.Modified, image.Extension, image.ItemTMDB_ID = modified.Time, extension.String, item.TMDB_ID
		add(saved)
	}
	if err := rows.Err(); err != nil {
		return nil, dbError(ctx, "Reading the saved images", "Failed to read the saved images", err)
	}

	assets, Err := ListSavedAssets(ctx, SavedAssetsFilter{})
	if Err.Message != "" {
		return nil, Err
	}
	for _, asset := range assets {
		add(SavedImage{
			Item: models.MediaItem{TMDB_ID: asset.TMDB_ID, LibraryTitle: asset.LibraryTitle, Edition: asset.Edition,
				Type: asset.ItemType, Title: asset.ItemTitle, Year: asset.ItemYear},
			Image: asset.ImageFile,
		})
	}
	return images, logging.LogErrorInfo{}
}

// CheckedImage is what a check found for an image, New is false when it was saved before
type CheckedImage struct {
	AppliedImage
	New    bool
	Before AppliedImage // What was saved before the check
}

// SaveCheckedImages saves what a check found. An image downloaded since the check read it keeps what the download saved.
func SaveCheckedImages(ctx context.Context, images []CheckedImage) logging.LogErrorInfo {
	if len(images) == 0 {
		return logging.LogErrorInfo{}
	}
	conn, _, Err := GetDBConnection(ctx)
	if Err.Message != "" {
		return Err
	}
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return dbError(ctx, "Saving the checked images", "Failed to save the checked images", err)
	}
	defer func() { _ = tx.Rollback() }()
	for _, image := range images {
		season, episode := spotNumber(image.SeasonNumber), spotNumber(image.EpisodeNumber)
		if image.New {
			_, err = tx.ExecContext(ctx, `
INSERT INTO AppliedImages (tmdb_id, library_title, edition, image_type, season_number, episode_number, server_id,
    image_id, server_image_id, picture_hash, server_updated_at, saved_at, from_download)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0)
ON CONFLICT DO NOTHING;`, image.TMDB_ID, image.LibraryTitle, image.Edition, image.ImageType, season, episode, image.ServerID,
				image.ImageID, image.ServerImageID, image.PictureHash, image.ServerUpdatedAt, image.SavedAt)
		} else {
			_, err = tx.ExecContext(ctx, `
UPDATE AppliedImages SET server_image_id = ?, picture_hash = ?, server_updated_at = ?, changed_at = ?, changed_to = ?
WHERE tmdb_id = ? AND library_title = ? AND edition = ? AND image_type = ? AND season_number = ? AND episode_number = ? AND server_id = ?
    AND image_id = ? AND server_image_id = ? AND saved_at = ?;`,
				image.ServerImageID, image.PictureHash, image.ServerUpdatedAt, image.ChangedAt, image.ChangedTo,
				image.TMDB_ID, image.LibraryTitle, image.Edition, image.ImageType, season, episode, image.ServerID,
				image.Before.ImageID, image.Before.ServerImageID, image.Before.SavedAt)
		}
		if err != nil {
			return dbError(ctx, "Saving a checked image", "Failed to save a checked image", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return dbError(ctx, "Saving the checked images", "Failed to save the checked images", err)
	}
	return logging.LogErrorInfo{}
}

// ListAppliedImageServers is the IDs of the media servers with images saved
func ListAppliedImageServers(ctx context.Context) ([]string, logging.LogErrorInfo) {
	conn, _, Err := GetDBConnection(ctx)
	if Err.Message != "" {
		return nil, Err
	}
	rows, err := conn.QueryContext(ctx, `SELECT DISTINCT server_id FROM AppliedImages;`)
	if err != nil {
		return nil, dbError(ctx, "Getting the applied images", "Failed to get the media servers of the applied images", err)
	}
	defer rows.Close()
	servers := []string{}
	for rows.Next() {
		var server string
		if err := rows.Scan(&server); err != nil {
			return nil, dbError(ctx, "Getting the applied images", "Failed to get the media servers of the applied images", err)
		}
		servers = append(servers, server)
	}
	if err := rows.Err(); err != nil {
		return nil, dbError(ctx, "Getting the applied images", "Failed to get the media servers of the applied images", err)
	}
	return servers, logging.LogErrorInfo{}
}

// AppliedImagesGrace is how long images that aren't in a saved set are kept, as a download saves its images' IDs before its sets
const AppliedImagesGrace = time.Hour
