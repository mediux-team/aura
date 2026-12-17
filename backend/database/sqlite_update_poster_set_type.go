package database

import (
	"aura/logging"
	"context"
)

// UpdatePosterSetType changes a saved set's type, for every item it's saved for
func (s *SQliteDB) UpdatePosterSetType(ctx context.Context, setID string, setType string) (Err logging.LogErrorInfo) {
	ctx, logAction := logging.AddSubActionToContext(ctx, "Updating a saved set's type", logging.LevelTrace)
	defer logAction.Complete()

	result, err := s.conn.ExecContext(ctx, `UPDATE PosterSets SET type = ? WHERE set_id = ? AND type <> ?;`, setType, setID, setType)
	if err != nil {
		logAction.SetError("Failed to update the saved set's type", "", map[string]any{"error": err.Error(), "set_id": setID, "type": setType})
		return *logAction.Error
	}
	if changed, _ := result.RowsAffected(); changed > 0 {
		logAction.SetOutcomef("set %s is now a %s set", setID, setType)
	}
	return logging.LogErrorInfo{}
}
