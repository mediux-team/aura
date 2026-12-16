package migration

import (
	"aura/database"
	"aura/logging"
	"context"
)

// migrate_31_to_32 adds the table of sets that have images of types your saved items are missing
func migrate_31_to_32(ctx context.Context) logging.LogErrorInfo {
	ctx, logAction := logging.AddSubActionToContext(ctx, "Migrating Database from v31 to v32", logging.LevelInfo)
	defer logAction.Complete()

	if Err := database.Backup(ctx, 31, 32); Err.Message != "" {
		return Err
	}
	return database.CreateRecommendedSetsTable(ctx)
}
