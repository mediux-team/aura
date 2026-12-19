package database

import (
	"aura/logging"
	"context"
	"database/sql"
	"strings"
)

// TofaItem is the details aura keeps of a Tofa item, so a restart only gets the items that changed
type TofaItem struct {
	MediaID             string
	LibraryID           string
	Edition             string
	TMDB_ID             string
	IMDB_ID             string
	TVDB_ID             string
	IMDBRating          float64
	RottenTomatoesScore int
	ContentRating       string
	AddedAt             int64
	UpdatedAt           int64
	SeasonCount         int
	EpisodeCount        int
}

// tofaTablesSQL creates the tables, for new installs and the v35 to v36 migration
const tofaTablesSQL = `
CREATE TABLE IF NOT EXISTS TofaItems (
    server_id TEXT NOT NULL,
    media_id TEXT NOT NULL,
    library_id TEXT NOT NULL DEFAULT '',
    edition TEXT NOT NULL DEFAULT '',
    tmdb_id TEXT NOT NULL DEFAULT '',
    imdb_id TEXT NOT NULL DEFAULT '',
    tvdb_id TEXT NOT NULL DEFAULT '',
    imdb_rating REAL NOT NULL DEFAULT 0,
    rotten_tomatoes_score INTEGER NOT NULL DEFAULT 0,
    content_rating TEXT NOT NULL DEFAULT '',
    added_at INTEGER NOT NULL DEFAULT 0,
    updated_at INTEGER NOT NULL DEFAULT 0,
    season_count INTEGER NOT NULL DEFAULT 0,
    episode_count INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (server_id, media_id)
) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS TofaSync (
    server_id TEXT PRIMARY KEY,
    revision INTEGER NOT NULL DEFAULT 0
);`

func v36_CreateTofaTables(ctx context.Context, conn *sql.DB) (Err logging.LogErrorInfo) {
	ctx, logAction := logging.AddSubActionToContext(ctx, "Creating Tofa Tables", logging.LevelTrace)
	defer logAction.Complete()
	if _, err := conn.ExecContext(ctx, tofaTablesSQL); err != nil {
		logAction.SetError("Failed to create the Tofa tables", err.Error(), nil)
		return *logAction.Error
	}
	return logging.LogErrorInfo{}
}

// CreateTofaTables is for the v35 to v36 migration
func CreateTofaTables(ctx context.Context) logging.LogErrorInfo {
	conn, _, Err := GetDBConnection(ctx)
	if Err.Message != "" {
		return Err
	}
	return v36_CreateTofaTables(ctx, conn)
}

// GetTofaItems is the last change revision and the saved items of a Tofa server
func GetTofaItems(ctx context.Context, serverID string) (revision int64, items []TofaItem, Err logging.LogErrorInfo) {
	conn, _, Err := GetDBConnection(ctx)
	if Err.Message != "" {
		return 0, nil, Err
	}
	err := conn.QueryRowContext(ctx, `SELECT revision FROM TofaSync WHERE server_id = ?;`, serverID).Scan(&revision)
	if err == sql.ErrNoRows {
		return 0, nil, logging.LogErrorInfo{}
	}
	if err != nil {
		return 0, nil, dbError(ctx, "Getting the Tofa revision", "Failed to get the Tofa revision", err)
	}

	rows, err := conn.QueryContext(ctx, `
SELECT media_id, library_id, edition, tmdb_id, imdb_id, tvdb_id, imdb_rating, rotten_tomatoes_score,
    content_rating, added_at, updated_at, season_count, episode_count
FROM TofaItems WHERE server_id = ?;`, serverID)
	if err != nil {
		return 0, nil, dbError(ctx, "Getting the Tofa items", "Failed to get the Tofa items", err)
	}
	defer rows.Close()
	for rows.Next() {
		var item TofaItem
		if err := rows.Scan(&item.MediaID, &item.LibraryID, &item.Edition, &item.TMDB_ID, &item.IMDB_ID, &item.TVDB_ID,
			&item.IMDBRating, &item.RottenTomatoesScore, &item.ContentRating, &item.AddedAt, &item.UpdatedAt,
			&item.SeasonCount, &item.EpisodeCount); err != nil {
			return 0, nil, dbError(ctx, "Reading a Tofa item", "Failed to read a Tofa item", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return 0, nil, dbError(ctx, "Reading the Tofa items", "Failed to read the Tofa items", err)
	}
	return revision, items, logging.LogErrorInfo{}
}

// SaveTofaItems adds or replaces items of a Tofa server
func SaveTofaItems(ctx context.Context, serverID string, items []TofaItem) logging.LogErrorInfo {
	if len(items) == 0 {
		return logging.LogErrorInfo{}
	}
	conn, _, Err := GetDBConnection(ctx)
	if Err.Message != "" {
		return Err
	}
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return dbError(ctx, "Saving the Tofa items", "Failed to save the Tofa items", err)
	}
	defer func() { _ = tx.Rollback() }()
	stmt, err := tx.PrepareContext(ctx, `
INSERT INTO TofaItems (server_id, media_id, library_id, edition, tmdb_id, imdb_id, tvdb_id, imdb_rating,
    rotten_tomatoes_score, content_rating, added_at, updated_at, season_count, episode_count)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (server_id, media_id) DO UPDATE SET
    library_id = excluded.library_id, edition = excluded.edition, tmdb_id = excluded.tmdb_id,
    imdb_id = excluded.imdb_id, tvdb_id = excluded.tvdb_id, imdb_rating = excluded.imdb_rating,
    rotten_tomatoes_score = excluded.rotten_tomatoes_score, content_rating = excluded.content_rating,
    added_at = excluded.added_at, updated_at = excluded.updated_at,
    season_count = excluded.season_count, episode_count = excluded.episode_count;`)
	if err != nil {
		return dbError(ctx, "Saving the Tofa items", "Failed to save the Tofa items", err)
	}
	defer stmt.Close()
	for _, item := range items {
		if _, err := stmt.ExecContext(ctx, serverID, item.MediaID, item.LibraryID, item.Edition, item.TMDB_ID, item.IMDB_ID,
			item.TVDB_ID, item.IMDBRating, item.RottenTomatoesScore, item.ContentRating, item.AddedAt, item.UpdatedAt,
			item.SeasonCount, item.EpisodeCount); err != nil {
			return dbError(ctx, "Saving a Tofa item", "Failed to save a Tofa item", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return dbError(ctx, "Saving the Tofa items", "Failed to save the Tofa items", err)
	}
	return logging.LogErrorInfo{}
}

// SyncTofaItems removes the changed items, or all of them, and saves the new revision
func SyncTofaItems(ctx context.Context, serverID string, revision int64, changedIDs []string, removeAll bool) logging.LogErrorInfo {
	conn, _, Err := GetDBConnection(ctx)
	if Err.Message != "" {
		return Err
	}
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return dbError(ctx, "Saving the Tofa changes", "Failed to save the Tofa changes", err)
	}
	defer func() { _ = tx.Rollback() }()
	if removeAll {
		_, err = tx.ExecContext(ctx, `DELETE FROM TofaItems WHERE server_id = ?;`, serverID)
	}
	// Removed a few hundred at a time, under SQLite's limit
	for start := 0; err == nil && !removeAll && start < len(changedIDs); start += 500 {
		ids := changedIDs[start:min(start+500, len(changedIDs))]
		args := []any{serverID}
		for _, id := range ids {
			args = append(args, id)
		}
		_, err = tx.ExecContext(ctx, `DELETE FROM TofaItems WHERE server_id = ? AND media_id IN (?`+strings.Repeat(", ?", len(ids)-1)+`);`, args...)
	}
	if err == nil {
		_, err = tx.ExecContext(ctx, `
INSERT INTO TofaSync (server_id, revision) VALUES (?, ?)
ON CONFLICT (server_id) DO UPDATE SET revision = excluded.revision;`, serverID, revision)
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		return dbError(ctx, "Saving the Tofa changes", "Failed to save the Tofa changes", err)
	}
	return logging.LogErrorInfo{}
}
