package database

import (
	"aura/logging"
	"context"
)

// SetRemovedFromMediux says whether a saved set is no longer on MediUX, for the items and collections it's saved for
func SetRemovedFromMediux(ctx context.Context, setID string, removed bool) logging.LogErrorInfo {
	conn, _, Err := GetDBConnection(ctx)
	if Err.Message != "" {
		return Err
	}
	for _, query := range []string{
		`UPDATE PosterSets SET removed = ? WHERE set_id = ?;`,
		`UPDATE SavedCollections SET removed = ? WHERE set_id = ?;`,
	} {
		if _, err := conn.ExecContext(ctx, query, removed, setID); err != nil {
			return logging.LogErrorInfo{Message: "Failed to save whether the set is on MediUX", Detail: map[string]any{"error": err.Error(), "set_id": setID}}
		}
	}
	return logging.LogErrorInfo{}
}
