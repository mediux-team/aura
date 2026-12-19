package migration

import (
	"aura/database"
	"aura/logging"
	"context"
)

// migrate_35_to_36 adds the tables that keep Tofa's items between restarts
func migrate_35_to_36(ctx context.Context) logging.LogErrorInfo {
	ctx, logAction := logging.AddSubActionToContext(ctx, "Migrating Database from v35 to v36", logging.LevelInfo)
	defer logAction.Complete()

	if Err := database.Backup(ctx, 35, 36); Err.Message != "" {
		return Err
	}
	return database.CreateTofaTables(ctx)
}
