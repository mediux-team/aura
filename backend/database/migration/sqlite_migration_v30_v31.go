package migration

import (
	"aura/database"
	"aura/logging"
	"context"
)

// Keep the last complete list of followed and hidden creators with the MediUX account.
func migrate_30_to_31(ctx context.Context) logging.LogErrorInfo {
	ctx, logAction := logging.AddSubActionToContext(ctx, "Migrating Database from v30 to v31", logging.LevelInfo)
	defer logAction.Complete()

	// New installs and upgrades from before v22 already have the column.
	if exists, Err := checkColumnExists(ctx, "MediuxConnection", "relationships"); Err.Message != "" || exists {
		return Err
	}
	if Err := database.Backup(ctx, 30, 31); Err.Message != "" {
		return Err
	}
	conn, _, Err := database.GetDBConnection(ctx)
	if Err.Message != "" {
		return Err
	}
	if _, err := conn.ExecContext(ctx, "ALTER TABLE MediuxConnection ADD COLUMN relationships TEXT"); err != nil {
		logAction.SetError("Failed to add MediUX relationships", err.Error(), nil)
		return *logAction.Error
	}
	return logging.LogErrorInfo{}
}
