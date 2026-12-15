package database

import (
	"aura/logging"
	"context"
	"database/sql"
	"strings"
)

// The image type picks a saved set has had since 1.1.0, off for sets saved before
var savedItemsImageTypeColumns = []string{
	"ALTER TABLE SavedItems ADD COLUMN logo_selected INTEGER NOT NULL DEFAULT 0 CHECK (logo_selected IN (0,1));",
	"ALTER TABLE SavedItems ADD COLUMN square_art_selected INTEGER NOT NULL DEFAULT 0 CHECK (square_art_selected IN (0,1));",
	"ALTER TABLE SavedItems ADD COLUMN season_backdrop_selected INTEGER NOT NULL DEFAULT 0 CHECK (season_backdrop_selected IN (0,1));",
	"ALTER TABLE SavedItems ADD COLUMN thumb_selected INTEGER NOT NULL DEFAULT 0 CHECK (thumb_selected IN (0,1));",
}

// UpdateSavedItemsImageTypes adds the logo, square art, season backdrop and thumb picks to saved sets,
// and makes a special season poster pick a season poster pick, as specials are season 0 of the season posters
func UpdateSavedItemsImageTypes(ctx context.Context, conn *sql.DB) logging.LogErrorInfo {
	for _, query := range savedItemsImageTypeColumns {
		// A table that already has the column, like a new install's, is left as it is
		if _, err := conn.ExecContext(ctx, query); err != nil && !strings.Contains(err.Error(), "duplicate column name") {
			return logging.LogErrorInfo{Message: "Failed to add the new image types to saved sets", Detail: map[string]any{"error": err.Error(), "query": query}}
		}
	}

	var specials int
	if err := conn.QueryRowContext(ctx, `SELECT COUNT(*) FROM pragma_table_info('SavedItems') WHERE name = 'special_season_poster_selected';`).Scan(&specials); err != nil {
		return logging.LogErrorInfo{Message: "Failed to read the saved sets table", Detail: map[string]any{"error": err.Error()}}
	}
	if specials == 0 {
		return logging.LogErrorInfo{}
	}
	for _, query := range []string{
		"UPDATE SavedItems SET season_poster_selected = 1 WHERE special_season_poster_selected = 1;",
		"ALTER TABLE SavedItems DROP COLUMN special_season_poster_selected;",
	} {
		if _, err := conn.ExecContext(ctx, query); err != nil {
			return logging.LogErrorInfo{Message: "Failed to move special season posters to season posters", Detail: map[string]any{"error": err.Error(), "query": query}}
		}
	}
	return logging.LogErrorInfo{}
}

// MergeSpecialsIntoSeasonPosters counts the special season posters of past downloads as season posters
func MergeSpecialsIntoSeasonPosters(ctx context.Context, conn *sql.DB) logging.LogErrorInfo {
	query := `
UPDATE DownloadEvents
SET image_types = json_remove(
    json_set(image_types, '$.season_poster',
        COALESCE(json_extract(image_types, '$.season_poster'), 0) + json_extract(image_types, '$.special_season_poster')),
    '$.special_season_poster')
WHERE json_valid(image_types) AND json_extract(image_types, '$.special_season_poster') IS NOT NULL;`
	if _, err := conn.ExecContext(ctx, query); err != nil {
		return logging.LogErrorInfo{Message: "Failed to count past special season posters as season posters", Detail: map[string]any{"error": err.Error()}}
	}
	return logging.LogErrorInfo{}
}
