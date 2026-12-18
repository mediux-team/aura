package database

import (
	"aura/logging"
	"context"
	"database/sql"
	"time"
)

// RecommendationDismissal is a recommended set, or every recommended set of an item, you don't want to see
type RecommendationDismissal struct {
	ItemKey
	SetID        string     // Empty for every set of the item
	UntilUpdated *time.Time // The set shows again once MediUX updates it after this, nil hides it for good
	DismissedAt  time.Time
}

// recommendationDismissalsTableSQL creates the table, for new installs and the v33 to v34 migration
const recommendationDismissalsTableSQL = `
CREATE TABLE IF NOT EXISTS RecommendationDismissals (
    tmdb_id TEXT NOT NULL,
    library_title TEXT NOT NULL,
    edition TEXT NOT NULL DEFAULT '',
    set_id TEXT NOT NULL DEFAULT '',
    until_updated TIMESTAMP,
    dismissed_at TIMESTAMP NOT NULL,
    PRIMARY KEY (tmdb_id, library_title, edition, set_id)
) WITHOUT ROWID;`

func v34_CreateRecommendationDismissalsTable(ctx context.Context, conn *sql.DB) (Err logging.LogErrorInfo) {
	ctx, logAction := logging.AddSubActionToContext(ctx, "Creating RecommendationDismissals Table", logging.LevelTrace)
	defer logAction.Complete()
	if _, err := conn.ExecContext(ctx, recommendationDismissalsTableSQL); err != nil {
		logAction.SetError("Failed to create the RecommendationDismissals table", err.Error(), nil)
		return *logAction.Error
	}
	return logging.LogErrorInfo{}
}

// CreateRecommendationDismissalsTable is for the v33 to v34 migration
func CreateRecommendationDismissalsTable(ctx context.Context) logging.LogErrorInfo {
	conn, _, Err := GetDBConnection(ctx)
	if Err.Message != "" {
		return Err
	}
	return v34_CreateRecommendationDismissalsTable(ctx, conn)
}

// DismissRecommendation hides a recommended set, or every recommended set of the item when SetID is empty
func DismissRecommendation(ctx context.Context, dismissal RecommendationDismissal) logging.LogErrorInfo {
	conn, _, Err := GetDBConnection(ctx)
	if Err.Message != "" {
		return Err
	}
	var until any
	if dismissal.UntilUpdated != nil {
		until = dismissal.UntilUpdated.UTC()
	}
	if _, err := conn.ExecContext(ctx, `
INSERT INTO RecommendationDismissals (tmdb_id, library_title, edition, set_id, until_updated, dismissed_at)
VALUES (?, ?, ?, ?, ?, ?)
ON CONFLICT (tmdb_id, library_title, edition, set_id) DO UPDATE SET
    until_updated = excluded.until_updated, dismissed_at = excluded.dismissed_at;`,
		dismissal.TMDB_ID, dismissal.LibraryTitle, dismissal.Edition, dismissal.SetID, until, time.Now().UTC()); err != nil {
		return dbError(ctx, "Dismissing a recommended set", "Failed to dismiss the recommended set", err)
	}
	return logging.LogErrorInfo{}
}

// RestoreRecommendation removes one dismissal. An empty setID removes only the item-wide dismissal.
func RestoreRecommendation(ctx context.Context, item ItemKey, setID string) logging.LogErrorInfo {
	conn, _, Err := GetDBConnection(ctx)
	if Err.Message != "" {
		return Err
	}
	if _, err := conn.ExecContext(ctx, `
DELETE FROM RecommendationDismissals WHERE tmdb_id = ? AND library_title = ? AND edition = ? AND set_id = ?;`,
		item.TMDB_ID, item.LibraryTitle, item.Edition, setID); err != nil {
		return dbError(ctx, "Restoring a recommended set", "Failed to restore the recommended set", err)
	}
	return logging.LogErrorInfo{}
}

// ListRecommendationDismissals is every dismissed recommendation
func ListRecommendationDismissals(ctx context.Context) ([]RecommendationDismissal, logging.LogErrorInfo) {
	dismissals := []RecommendationDismissal{}
	conn, _, Err := GetDBConnection(ctx)
	if Err.Message != "" {
		return dismissals, Err
	}
	rows, err := conn.QueryContext(ctx, `
SELECT tmdb_id, library_title, edition, set_id, until_updated, dismissed_at FROM RecommendationDismissals;`)
	if err != nil {
		return dismissals, dbError(ctx, "Getting the dismissed recommendations", "Failed to read the dismissed recommendations", err)
	}
	defer rows.Close()
	for rows.Next() {
		var dismissal RecommendationDismissal
		var until sql.NullTime
		if err := rows.Scan(&dismissal.TMDB_ID, &dismissal.LibraryTitle, &dismissal.Edition, &dismissal.SetID, &until, &dismissal.DismissedAt); err != nil {
			return dismissals, dbError(ctx, "Getting the dismissed recommendations", "Failed to read a dismissed recommendation", err)
		}
		if until.Valid {
			dismissal.UntilUpdated = &until.Time
		}
		dismissals = append(dismissals, dismissal)
	}
	if err := rows.Err(); err != nil {
		return dismissals, dbError(ctx, "Getting the dismissed recommendations", "Failed to read the dismissed recommendations", err)
	}
	return dismissals, logging.LogErrorInfo{}
}
