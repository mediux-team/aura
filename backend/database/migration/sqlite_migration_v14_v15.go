package migration

import (
	"aura/database"
	"aura/logging"
	"context"
)

// migrate_14_to_15 adds the statistics tables. RunMigrations counts the saved sets after the last migration.
func migrate_14_to_15(ctx context.Context) (Err logging.LogErrorInfo) {
	ctx, logAction := logging.AddSubActionToContext(ctx, "Migrating Database from v14 to v15", logging.LevelInfo)
	defer logAction.Complete()
	logging.Event(ctx, logging.LevelInfo, "Starting database migration", map[string]any{"From Version": 14, "To Version": 15})

	backupErr := database.Backup(ctx, 14, 15)
	if backupErr.Message != "" {
		return backupErr
	}

	if Err := database.CreateStatisticsTables(ctx); Err.Message != "" {
		return Err
	}

	logging.Event(ctx, logging.LevelInfo, "Database migration v14.0 to v15.0 completed successfully", nil)
	return logging.LogErrorInfo{}
}
