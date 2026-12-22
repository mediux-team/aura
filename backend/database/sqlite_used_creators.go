package database

import (
	"aura/logging"
	"context"
	"strings"
)

// GetUsedCreators is every creator with something saved or downloaded before, lowercase
func GetUsedCreators(ctx context.Context) (map[string]bool, logging.LogErrorInfo) {
	conn, _, Err := GetDBConnection(ctx)
	if Err.Message != "" {
		return nil, Err
	}
	rows, err := conn.QueryContext(ctx, `
		SELECT ps.creator FROM PosterSets ps JOIN SavedItems si ON si.poster_set_id = ps.id
		UNION SELECT creator FROM SavedAssets
		UNION SELECT set_creator FROM SavedCollections
		UNION SELECT set_creator FROM DownloadEvents;
	`)
	if err != nil {
		return nil, dbError(ctx, "Getting the used creators", "Failed to get the creators used before", err)
	}
	defer rows.Close()
	used := map[string]bool{}
	for rows.Next() {
		var creator string
		if err := rows.Scan(&creator); err != nil {
			return nil, dbError(ctx, "Getting the used creators", "Failed to read a creator used before", err)
		}
		if creator != "" {
			used[strings.ToLower(creator)] = true
		}
	}
	if err := rows.Err(); err != nil {
		return nil, dbError(ctx, "Getting the used creators", "Failed to read the creators used before", err)
	}
	return used, logging.LogErrorInfo{}
}
