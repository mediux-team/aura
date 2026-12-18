package database

import (
	"aura/logging"
	"aura/models"
	"context"
	"database/sql"
	"encoding/json"
	"strings"
	"time"
)

// ItemKey is a saved item in a library
type ItemKey struct {
	TMDB_ID      string
	LibraryTitle string
	Edition      string
}

// RecommendedSet is a set on MediUX that has images of types the item is missing
type RecommendedSet struct {
	ItemKey
	SetID        string
	SetType      string // movie, show or collection
	SetTitle     string
	Creator      string
	Fills        []string // The missing types the set has an image of
	Image        *models.ImageFile
	FillImages   map[string]models.ImageFile // An image of each type in Fills, for the item
	SetUpdatedAt time.Time
	FoundAt      time.Time
}

// recommendedSetsTableSQL creates the table, for new installs and the v31 to v32 migration
const recommendedSetsTableSQL = `
CREATE TABLE IF NOT EXISTS RecommendedSets (
    tmdb_id TEXT NOT NULL,
    library_title TEXT NOT NULL,
    edition TEXT NOT NULL DEFAULT '',
    set_id TEXT NOT NULL,
    set_type TEXT NOT NULL,
    set_title TEXT NOT NULL DEFAULT '',
    creator TEXT NOT NULL DEFAULT '',
    image_types TEXT NOT NULL DEFAULT '[]',
    image TEXT,
    fill_images TEXT NOT NULL DEFAULT '{}',
    set_updated_at TIMESTAMP,
    found_at TIMESTAMP NOT NULL,
    PRIMARY KEY (tmdb_id, library_title, edition, set_id)
) WITHOUT ROWID;`

func v32_CreateRecommendedSetsTable(ctx context.Context, conn *sql.DB) (Err logging.LogErrorInfo) {
	ctx, logAction := logging.AddSubActionToContext(ctx, "Creating RecommendedSets Table", logging.LevelTrace)
	defer logAction.Complete()
	if _, err := conn.ExecContext(ctx, recommendedSetsTableSQL); err != nil {
		logAction.SetError("Failed to create the RecommendedSets table", err.Error(), nil)
		return *logAction.Error
	}
	return logging.LogErrorInfo{}
}

// CreateRecommendedSetsTable is for the v31 to v32 migration
func CreateRecommendedSetsTable(ctx context.Context) logging.LogErrorInfo {
	conn, _, Err := GetDBConnection(ctx)
	if Err.Message != "" {
		return Err
	}
	return v32_CreateRecommendedSetsTable(ctx, conn)
}

// AllSavedSets is every saved item's saved sets, with the image types each has, without ignored items
func AllSavedSets(ctx context.Context) (map[ItemKey][]models.DBSavedSet, logging.LogErrorInfo) {
	saved := map[ItemKey][]models.DBSavedSet{}
	conn, _, Err := GetDBConnection(ctx)
	if Err.Message != "" {
		return saved, Err
	}
	rows, err := conn.QueryContext(ctx, `
SELECT si.tmdb_id, si.library_title, si.edition, ps.set_id, ps.creator,
    si.poster_selected, si.backdrop_selected, si.season_poster_selected, si.season_backdrop_selected,
    si.titlecard_selected, si.logo_selected, si.square_art_selected, si.thumb_selected,
    `+savedImageTypes+`
FROM SavedItems si
JOIN PosterSets ps ON ps.id = si.poster_set_id
WHERE NOT EXISTS (SELECT 1 FROM IgnoredItems ii WHERE ii.tmdb_id = si.tmdb_id AND ii.library_title = si.library_title AND ii.edition = si.edition);`)
	if err != nil {
		return saved, dbError(ctx, "Getting every saved set", "Failed to read the saved sets", err)
	}
	defer rows.Close()
	for rows.Next() {
		var key ItemKey
		var set models.DBSavedSet
		var poster, backdrop, seasonPoster, seasonBackdrop, titlecard, logo, squareArt, thumb int
		var imageTypes sql.NullString
		if err := rows.Scan(&key.TMDB_ID, &key.LibraryTitle, &key.Edition, &set.ID, &set.Creator,
			&poster, &backdrop, &seasonPoster, &seasonBackdrop, &titlecard, &logo, &squareArt, &thumb, &imageTypes); err != nil {
			return saved, dbError(ctx, "Getting every saved set", "Failed to read a saved set", err)
		}
		set.SelectedTypes = models.SelectedTypes{
			Poster: poster == 1, Backdrop: backdrop == 1, SeasonPoster: seasonPoster == 1, SeasonBackdrop: seasonBackdrop == 1,
			Titlecard: titlecard == 1, Logo: logo == 1, SquareArt: squareArt == 1, Thumb: thumb == 1,
		}
		if imageTypes.String != "" {
			set.ImageTypes = strings.Split(imageTypes.String, ",")
		}
		saved[key] = append(saved[key], set)
	}
	if err := rows.Err(); err != nil {
		return saved, dbError(ctx, "Getting every saved set", "Failed to read the saved sets", err)
	}
	return saved, logging.LogErrorInfo{}
}

// ReplaceRecommendedSets keeps these sets as the item's recommended sets, in place of the ones before.
// A set already recommended keeps when it was first found.
func ReplaceRecommendedSets(ctx context.Context, item ItemKey, sets []RecommendedSet) logging.LogErrorInfo {
	fail := func(err error) logging.LogErrorInfo {
		return dbError(ctx, "Saving the recommended sets", "Failed to save the item's recommended sets", err)
	}
	conn, _, Err := GetDBConnection(ctx)
	if Err.Message != "" {
		return Err
	}
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return fail(err)
	}
	defer func() { _ = tx.Rollback() }()

	foundAt := map[string]time.Time{}
	rows, err := tx.QueryContext(ctx, `SELECT set_id, found_at FROM RecommendedSets WHERE tmdb_id = ? AND library_title = ? AND edition = ?;`,
		item.TMDB_ID, item.LibraryTitle, item.Edition)
	if err != nil {
		return fail(err)
	}
	for rows.Next() {
		var setID string
		var found time.Time
		if err := rows.Scan(&setID, &found); err != nil {
			rows.Close()
			return fail(err)
		}
		foundAt[setID] = found
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return fail(err)
	}

	if _, err := tx.ExecContext(ctx, `DELETE FROM RecommendedSets WHERE tmdb_id = ? AND library_title = ? AND edition = ?;`,
		item.TMDB_ID, item.LibraryTitle, item.Edition); err != nil {
		return fail(err)
	}
	now := time.Now().UTC()
	for _, set := range sets {
		fills, err := json.Marshal(nonNilStrings(set.Fills))
		if err != nil {
			return fail(err)
		}
		fillImages, err := json.Marshal(nonNilImages(set.FillImages))
		if err != nil {
			return fail(err)
		}
		var image sql.NullString
		if set.Image != nil {
			data, err := json.Marshal(set.Image)
			if err != nil {
				return fail(err)
			}
			image = sql.NullString{String: string(data), Valid: true}
		}
		found, ok := foundAt[set.SetID]
		if !ok {
			found = now
		}
		var updatedAt sql.NullTime
		if !set.SetUpdatedAt.IsZero() {
			updatedAt = sql.NullTime{Time: set.SetUpdatedAt.UTC(), Valid: true}
		}
		if _, err := tx.ExecContext(ctx, `
INSERT INTO RecommendedSets (tmdb_id, library_title, edition, set_id, set_type, set_title, creator, image_types, image, fill_images, set_updated_at, found_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);`,
			item.TMDB_ID, item.LibraryTitle, item.Edition, set.SetID, set.SetType, set.SetTitle, set.Creator, string(fills), image, string(fillImages), updatedAt, found.UTC()); err != nil {
			return fail(err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fail(err)
	}
	return logging.LogErrorInfo{}
}

// nonNilImages is images, or an empty map so it's stored as {}
func nonNilImages(images map[string]models.ImageFile) map[string]models.ImageFile {
	if images == nil {
		return map[string]models.ImageFile{}
	}
	return images
}

// AddRecommendedSetFillImages is for the v34 to v35 migration
func AddRecommendedSetFillImages(ctx context.Context) logging.LogErrorInfo {
	conn, _, Err := GetDBConnection(ctx)
	if Err.Message != "" {
		return Err
	}
	if _, err := conn.ExecContext(ctx, `ALTER TABLE RecommendedSets ADD COLUMN fill_images TEXT NOT NULL DEFAULT '{}';`); err != nil {
		return dbError(ctx, "Adding the recommended sets' fill images", "Failed to add the fill_images column", err)
	}
	return logging.LogErrorInfo{}
}

// ListRecommendedSets is every item's recommended sets
func ListRecommendedSets(ctx context.Context) ([]RecommendedSet, logging.LogErrorInfo) {
	sets := []RecommendedSet{}
	conn, _, Err := GetDBConnection(ctx)
	if Err.Message != "" {
		return sets, Err
	}
	rows, err := conn.QueryContext(ctx, `
SELECT tmdb_id, library_title, edition, set_id, set_type, set_title, creator, image_types, image, fill_images, set_updated_at, found_at
FROM RecommendedSets;`)
	if err != nil {
		return sets, dbError(ctx, "Getting the recommended sets", "Failed to read the recommended sets", err)
	}
	defer rows.Close()
	for rows.Next() {
		var set RecommendedSet
		var fills, fillImages string
		var image sql.NullString
		var updatedAt sql.NullTime
		if err := rows.Scan(&set.TMDB_ID, &set.LibraryTitle, &set.Edition, &set.SetID, &set.SetType, &set.SetTitle, &set.Creator,
			&fills, &image, &fillImages, &updatedAt, &set.FoundAt); err != nil {
			return sets, dbError(ctx, "Getting the recommended sets", "Failed to read a recommended set", err)
		}
		_ = json.Unmarshal([]byte(fills), &set.Fills)
		_ = json.Unmarshal([]byte(fillImages), &set.FillImages)
		if image.Valid {
			var file models.ImageFile
			if json.Unmarshal([]byte(image.String), &file) == nil {
				set.Image = &file
			}
		}
		if updatedAt.Valid {
			set.SetUpdatedAt = updatedAt.Time
		}
		sets = append(sets, set)
	}
	if err := rows.Err(); err != nil {
		return sets, dbError(ctx, "Getting the recommended sets", "Failed to read the recommended sets", err)
	}
	return sets, logging.LogErrorInfo{}
}
