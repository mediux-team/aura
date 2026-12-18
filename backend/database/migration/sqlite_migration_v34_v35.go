package migration

import (
	"aura/database"
	"aura/logging"
	"context"
)

// migrate_34_to_35 keeps an image of each missing type a recommended set has
func migrate_34_to_35(ctx context.Context) logging.LogErrorInfo {
	ctx, logAction := logging.AddSubActionToContext(ctx, "Migrating Database from v34 to v35", logging.LevelInfo)
	defer logAction.Complete()

	// New installs already have the column
	if exists, Err := checkColumnExists(ctx, "RecommendedSets", "fill_images"); Err.Message != "" || exists {
		return Err
	}
	if Err := database.Backup(ctx, 34, 35); Err.Message != "" {
		return Err
	}
	return database.AddRecommendedSetFillImages(ctx)
}
