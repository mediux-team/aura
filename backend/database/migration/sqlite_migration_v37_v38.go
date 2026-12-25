package migration

import (
	"aura/database"
	"aura/logging"
	"context"
)

// migrate_37_to_38 adds the table that keeps the IDs media servers gave the applied images
func migrate_37_to_38(ctx context.Context) logging.LogErrorInfo {
	ctx, logAction := logging.AddSubActionToContext(ctx, "Migrating Database from v37 to v38", logging.LevelInfo)
	defer logAction.Complete()

	if Err := database.Backup(ctx, 37, 38); Err.Message != "" {
		return Err
	}
	return database.CreateAppliedImagesTable(ctx)
}
