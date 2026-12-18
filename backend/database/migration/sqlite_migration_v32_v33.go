package migration

import (
	"aura/database"
	"aura/logging"
	"context"
)

// migrate_32_to_33 keeps the warnings of each set's download in the Download History
func migrate_32_to_33(ctx context.Context) logging.LogErrorInfo {
	ctx, logAction := logging.AddSubActionToContext(ctx, "Migrating Database from v32 to v33", logging.LevelInfo)
	defer logAction.Complete()

	// New installs already have the column
	if exists, Err := checkColumnExists(ctx, "DownloadHistory", "warnings"); Err.Message != "" || exists {
		return Err
	}
	if Err := database.Backup(ctx, 32, 33); Err.Message != "" {
		return Err
	}
	conn, _, Err := database.GetDBConnection(ctx)
	if Err.Message != "" {
		return Err
	}
	if _, err := conn.ExecContext(ctx, "ALTER TABLE DownloadHistory ADD COLUMN warnings TEXT NOT NULL DEFAULT '[]'"); err != nil {
		logAction.SetError("Failed to add the Download History warnings", err.Error(), nil)
		return *logAction.Error
	}
	return logging.LogErrorInfo{}
}
