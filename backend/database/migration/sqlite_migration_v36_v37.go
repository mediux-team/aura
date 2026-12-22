package migration

import (
	"aura/database"
	"aura/logging"
	"context"
)

// migrate_36_to_37 marks the saved sets and collection images that are no longer on MediUX
func migrate_36_to_37(ctx context.Context) logging.LogErrorInfo {
	ctx, logAction := logging.AddSubActionToContext(ctx, "Migrating Database from v36 to v37", logging.LevelInfo)
	defer logAction.Complete()

	// New installs already have the columns
	missing := []string{}
	for _, table := range []string{"PosterSets", "SavedCollections"} {
		exists, Err := checkColumnExists(ctx, table, "removed")
		if Err.Message != "" {
			return Err
		}
		if !exists {
			missing = append(missing, table)
		}
	}
	if len(missing) == 0 {
		return logging.LogErrorInfo{}
	}

	if Err := database.Backup(ctx, 36, 37); Err.Message != "" {
		return Err
	}
	conn, _, Err := database.GetDBConnection(ctx)
	if Err.Message != "" {
		return Err
	}
	for _, table := range missing {
		if _, err := conn.ExecContext(ctx, "ALTER TABLE "+table+" ADD COLUMN removed INTEGER NOT NULL DEFAULT 0 CHECK (removed IN (0,1))"); err != nil {
			logAction.SetError("Failed to add the removed column to "+table, err.Error(), nil)
			return *logAction.Error
		}
	}
	return logging.LogErrorInfo{}
}
