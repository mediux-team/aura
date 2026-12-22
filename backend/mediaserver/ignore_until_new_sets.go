package mediaserver

import (
	"aura/database"
	"aura/logging"
	"aura/models"
	"context"
	"strings"
)

// IgnoreUntilNewSets ignores the item until MediUX has a set or standalone image it doesn't have now.
// An item without any is ignored until a set is available. Nothing changes when MediUX can't be reached.
func IgnoreUntilNewSets(ctx context.Context, item models.MediaItem) (mode string, Err logging.LogErrorInfo) {
	sets, Err := getItemSets(ctx, item)
	if Err.Message != "" {
		return "", Err
	}
	standalone, Err := getIgnoredStandalone(ctx, item.Type, item.TMDB_ID, nil)
	if Err.Message != "" {
		return "", Err
	}

	// Hidden creators' sets are saved too
	setIDs, assetIDs := []string{}, []string{}
	for _, set := range sets {
		setIDs = append(setIDs, set.ID)
	}
	for _, asset := range standalone {
		assetIDs = append(assetIDs, asset.ID)
	}
	mode = "until-new-set-available"
	if len(setIDs) == 0 && len(assetIDs) == 0 {
		mode = "until-set-available"
	}
	return mode, reIgnoreItem(ctx, item.TMDB_ID, item.LibraryTitle, item.Edition, mode, database.WithIgnoredStandalone(strings.Join(setIDs, ","), assetIDs))
}
