package database

import (
	"aura/logging"
	"aura/models"
	"context"
)

// AddMediaItemEpisodes adds the item's seasons and episodes to the saved show, and leaves the ones it has as they are
func (s *SQliteDB) AddMediaItemEpisodes(ctx context.Context, item models.MediaItem) (Err logging.LogErrorInfo) {
	fail := func(message string, err error) logging.LogErrorInfo {
		return dbError(ctx, "Adding new episodes to a saved show", message, err)
	}
	if item.Series == nil {
		return logging.LogErrorInfo{}
	}

	tx, err := s.conn.BeginTx(ctx, nil)
	if err != nil {
		return fail("Failed to start transaction", err)
	}
	defer func() { _ = tx.Rollback() }()

	var seriesID int64
	if err := tx.QueryRowContext(ctx, `
SELECT sr.id FROM Series sr JOIN MediaItems mi ON mi.id = sr.media_item_id
WHERE mi.tmdb_id = ? AND mi.library_title = ? AND mi.edition = ?;`, item.TMDB_ID, item.LibraryTitle, item.Edition).Scan(&seriesID); err != nil {
		return fail("Failed to find the saved show", err)
	}
	for _, season := range item.Series.Seasons {
		if _, err := tx.ExecContext(ctx, `
INSERT INTO Seasons (series_id, rating_key, season_number, episode_count) VALUES (?, ?, ?, 0)
ON CONFLICT(series_id, season_number) DO NOTHING;`, seriesID, season.RatingKey, season.SeasonNumber); err != nil {
			return fail("Failed to add a season", err)
		}
		var seasonID int64
		if err := tx.QueryRowContext(ctx, `SELECT id FROM Seasons WHERE series_id = ? AND season_number = ?;`,
			seriesID, season.SeasonNumber).Scan(&seasonID); err != nil {
			return fail("Failed to find the season", err)
		}
		for _, episode := range season.Episodes {
			if _, err := tx.ExecContext(ctx, `
INSERT INTO Episodes (season_id, rating_key, episode_number, title, path, size, duration) VALUES (?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(season_id, episode_number) DO NOTHING;`, seasonID, episode.RatingKey, episode.EpisodeNumber, episode.Title,
				episode.File.Path, episode.File.Size, episode.File.Duration); err != nil {
				return fail("Failed to add an episode", err)
			}
		}
		if _, err := tx.ExecContext(ctx, `
UPDATE Seasons SET episode_count = (SELECT COUNT(*) FROM Episodes WHERE season_id = Seasons.id) WHERE id = ?;`, seasonID); err != nil {
			return fail("Failed to update the season's episode count", err)
		}
	}
	if _, err := tx.ExecContext(ctx, `
UPDATE Series SET
  season_count = (SELECT COUNT(*) FROM Seasons WHERE series_id = Series.id),
  episode_count = (SELECT COUNT(*) FROM Episodes ep JOIN Seasons sn ON sn.id = ep.season_id WHERE sn.series_id = Series.id)
WHERE id = ?;`, seriesID); err != nil {
		return fail("Failed to update the show's episode count", err)
	}
	if err := tx.Commit(); err != nil {
		return fail("Failed to save the new episodes", err)
	}
	return logging.LogErrorInfo{}
}

// ShowsWithoutEveryTitlecard is the saved shows with an episode that no saved set or standalone image has a titlecard for.
// Specials don't count.
func ShowsWithoutEveryTitlecard(ctx context.Context) ([]ItemKey, logging.LogErrorInfo) {
	return showKeys(ctx, "Getting the shows without every titlecard", `
SELECT mi.tmdb_id, mi.library_title, mi.edition
FROM MediaItems mi
JOIN Series sr ON sr.media_item_id = mi.id
WHERE EXISTS (
    SELECT 1 FROM Seasons sn
    JOIN Episodes ep ON ep.season_id = sn.id
    WHERE sn.series_id = sr.id AND sn.season_number > 0
      AND NOT EXISTS (
          SELECT 1 FROM SavedItems si
          JOIN ImageFiles im ON im.poster_set_id = si.poster_set_id AND im.item_tmdb_id = si.tmdb_id
          WHERE si.tmdb_id = mi.tmdb_id AND si.library_title = mi.library_title AND si.edition = mi.edition
            AND si.titlecard_selected = 1 AND im.image_type = 'titlecard'
            AND (im.image_season_number = sn.season_number OR im.image_season_number IS NULL)
            AND (im.image_episode_number = ep.episode_number OR im.image_episode_number IS NULL)
      )
      AND NOT EXISTS (
          SELECT 1 FROM SavedAssets sa
          WHERE sa.tmdb_id = mi.tmdb_id AND sa.library_title = mi.library_title AND sa.edition = mi.edition
            AND sa.image_type = 'titlecard' AND sa.season_number = sn.season_number AND sa.episode_number = ep.episode_number
      )
);`)
}

// ShowsWithoutEverySeasonPoster is the saved shows with a season that no saved set or standalone image has a poster for.
// Specials don't count.
func ShowsWithoutEverySeasonPoster(ctx context.Context) ([]ItemKey, logging.LogErrorInfo) {
	return showKeys(ctx, "Getting the shows without every season poster", `
SELECT mi.tmdb_id, mi.library_title, mi.edition
FROM MediaItems mi
JOIN Series sr ON sr.media_item_id = mi.id
WHERE EXISTS (
    SELECT 1 FROM Seasons sn
    WHERE sn.series_id = sr.id AND sn.season_number > 0
      AND NOT EXISTS (
          SELECT 1 FROM SavedItems si
          JOIN ImageFiles im ON im.poster_set_id = si.poster_set_id AND im.item_tmdb_id = si.tmdb_id
          WHERE si.tmdb_id = mi.tmdb_id AND si.library_title = mi.library_title AND si.edition = mi.edition
            AND si.season_poster_selected = 1 AND im.image_type = 'season_poster'
            AND im.image_season_number = sn.season_number
      )
      AND NOT EXISTS (
          SELECT 1 FROM SavedAssets sa
          WHERE sa.tmdb_id = mi.tmdb_id AND sa.library_title = mi.library_title AND sa.edition = mi.edition
            AND sa.image_type = 'season_poster' AND sa.season_number = sn.season_number
      )
);`)
}

// showKeys returns the shows a query finds
func showKeys(ctx context.Context, action, query string) ([]ItemKey, logging.LogErrorInfo) {
	conn, _, Err := GetDBConnection(ctx)
	if Err.Message != "" {
		return nil, Err
	}
	fail := func(message string, err error) ([]ItemKey, logging.LogErrorInfo) {
		return nil, dbError(ctx, action, message, err)
	}
	rows, err := conn.QueryContext(ctx, query)
	if err != nil {
		return fail("Failed to get the shows", err)
	}
	defer rows.Close()
	shows := []ItemKey{}
	for rows.Next() {
		var show ItemKey
		if err := rows.Scan(&show.TMDB_ID, &show.LibraryTitle, &show.Edition); err != nil {
			return fail("Failed to read a show", err)
		}
		shows = append(shows, show)
	}
	if err := rows.Err(); err != nil {
		return fail("Failed to read the shows", err)
	}
	return shows, logging.LogErrorInfo{}
}
