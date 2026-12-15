package migration

import (
	"aura/database"
	"aura/logging"
	"context"
	"database/sql"
)

// migrate_29_to_30 makes the database ready for 1.1.0's image types: logos, square art, thumbs and
// season backdrops, with special season posters as season 0 of the season posters, and saved standalone images
func migrate_29_to_30(ctx context.Context) (Err logging.LogErrorInfo) {
	ctx, logAction := logging.AddSubActionToContext(ctx, "Migrating Database from v29 to v30", logging.LevelInfo)
	defer logAction.Complete()
	logging.Event(ctx, logging.LevelInfo, "Starting database migration", map[string]any{"From Version": 29, "To Version": 30})

	backupErr := database.Backup(ctx, 29, 30)
	if backupErr.Message != "" {
		return backupErr
	}

	conn, _, getDBConnErr := database.GetDBConnection(ctx)
	if getDBConnErr.Message != "" {
		return getDBConnErr
	}
	for _, step := range []func(context.Context, *sql.DB) logging.LogErrorInfo{
		database.UpdateSavedItemsImageTypes,
		database.MergeSpecialsIntoSeasonPosters,
		database.RebuildSavedCollectionsTable,
		database.RebuildImageFilesTable,
	} {
		if Err := step(ctx, conn); Err.Message != "" {
			logAction.SetErrorFromInfo(Err)
			return *logAction.Error
		}
	}

	// Standalone images saved for one spot each
	if Err := database.CreateSavedAssetsTable(ctx); Err.Message != "" {
		logAction.SetErrorFromInfo(Err)
		return *logAction.Error
	}

	logging.Event(ctx, logging.LevelInfo, "Database migration v29.0 to v30.0 completed successfully", nil)
	return logging.LogErrorInfo{}
}
