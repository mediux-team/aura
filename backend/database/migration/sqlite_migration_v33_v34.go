package migration

import (
	"aura/database"
	"aura/logging"
	"context"
)

// migrate_33_to_34 adds the table of recommended sets you dismissed
func migrate_33_to_34(ctx context.Context) logging.LogErrorInfo {
	ctx, logAction := logging.AddSubActionToContext(ctx, "Migrating Database from v33 to v34", logging.LevelInfo)
	defer logAction.Complete()

	if Err := database.Backup(ctx, 33, 34); Err.Message != "" {
		return Err
	}
	return database.CreateRecommendationDismissalsTable(ctx)
}
