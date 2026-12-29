package database

import (
	"aura/logging"
	"aura/models"
	"context"
)

func (s *SQliteDB) UpdateMediaItemFiles(ctx context.Context, item models.MediaItem) (Err logging.LogErrorInfo) {
	ctx, logAction := logging.AddSubActionToContext(ctx, "Updating MediaItem's file info in database", logging.LevelTrace)
	defer logAction.Complete()

	if s == nil || s.conn == nil {
		logAction.SetError("Database connection is nil", "", map[string]any{})
		return *logAction.Error
	}

	tx, err := s.conn.BeginTx(ctx, nil)
	if err != nil {
		logAction.SetError("Failed to start transaction", "", map[string]any{"error": err.Error()})
		return *logAction.Error
	}
	defer func() { _ = tx.Rollback() }()

	update := func(query string, args ...any) {
		if err == nil {
			_, err = tx.ExecContext(ctx, query, args...)
		}
	}

	var rowID int64
	err = tx.QueryRowContext(ctx, `UPDATE MediaItems SET rating_key = ? WHERE tmdb_id = ? AND library_title = ? AND edition = ? RETURNING id;`,
		item.RatingKey, item.TMDB_ID, item.LibraryTitle, item.Edition).Scan(&rowID)
	if item.Movie != nil {
		update(`UPDATE Movies SET path = ?, size = ?, duration = ? WHERE media_item_id = ?;`,
			item.Movie.File.Path, item.Movie.File.Size, item.Movie.File.Duration, rowID)
	}
	if item.Series != nil {
		update(`UPDATE Series SET location = ? WHERE media_item_id = ?;`, item.Series.Location, rowID)
		for _, season := range item.Series.Seasons {
			update(`UPDATE Seasons SET rating_key = ? WHERE season_number = ? AND series_id IN (SELECT id FROM Series WHERE media_item_id = ?);`,
				season.RatingKey, season.SeasonNumber, rowID)
			for _, episode := range season.Episodes {
				update(`
UPDATE Episodes SET rating_key = ?, path = ?, size = ?, duration = ?
WHERE episode_number = ? AND season_id IN (
  SELECT sn.id FROM Seasons sn JOIN Series sr ON sr.id = sn.series_id WHERE sr.media_item_id = ? AND sn.season_number = ?);`,
					episode.RatingKey, episode.File.Path, episode.File.Size, episode.File.Duration,
					episode.EpisodeNumber, rowID, season.SeasonNumber)
			}
		}
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		logAction.SetError("Failed to update the file info", "", map[string]any{"error": err.Error()})
		return *logAction.Error
	}
	return logging.LogErrorInfo{}
}
