package mediux

import (
	"aura/logging"
	"aura/models"
	"context"
	"fmt"
	"slices"
)

// GetItemSetList lists the MediUX sets of a show or movie, with the sets of a movie's collection. Sets don't have their images,
// LoadSetImages gets them when they're needed. A collection set may not have images for the movie.
func GetItemSetList(ctx context.Context, item models.MediaItem) (sets []models.SetRef, Err logging.LogErrorInfo) {
	ctx, logAction := logging.AddSubActionToContext(ctx, "Get Item Set List", logging.LevelDebug)
	defer logAction.Complete()

	family, known := map[string]string{"show": "shows", "movie": "movies"}[item.Type]
	if !known {
		return nil, logging.LogErrorInfo{}
	}
	summaries, Err := getTitleSets(ctx, family, item.TMDB_ID)
	if Err.Message != "" {
		logAction.SetErrorFromInfo(Err)
		return nil, *logAction.Error
	}
	sets = setRefs(summaries, item.Type, &apiTitleArtwork{Title: item.Title, Year: item.Year}, item.TMDB_ID, "")

	if item.Type == "movie" {
		// A movie MediUX doesn't have isn't in a collection
		collectionID, _, Err := MovieCollection(ctx, item.TMDB_ID)
		if Err.Message != "" && !IsNotFound(Err) {
			logAction.SetErrorFromInfo(Err)
			return nil, *logAction.Error
		}
		if collectionID != "" {
			summaries, Err := getTitleSets(ctx, "collections", collectionID)
			if Err.Message != "" {
				logAction.SetErrorFromInfo(Err)
				return nil, *logAction.Error
			}
			// Untitled sets are named after the collection
			collection := apiTitleArtwork{}
			if slices.ContainsFunc(summaries, func(set apiSetSummary) bool { return set.Title == fmt.Sprintf("Set #%d", set.ID) }) {
				collection.Title, _, _ = CollectionInfo(ctx, collectionID)
			}
			sets = slices.Concat(sets, setRefs(summaries, "collection", &collection, item.TMDB_ID, collectionID))
		}
	}
	logAction.AppendResult("sets", len(sets))
	return sets, logging.LogErrorInfo{}
}

// setRefs are the sets of an item from their summaries, without images. entity names the untitled ones.
func setRefs(summaries []apiSetSummary, setType string, entity *apiTitleArtwork, tmdbID, collectionID string) []models.SetRef {
	sets := []models.SetRef{}
	for _, summary := range summaries {
		sets = append(sets, models.SetRef{
			PosterSet: models.PosterSet{
				BaseSetInfo: setInfo(apiSet{ID: summary.ID, Title: summary.Title, Creator: summary.Creator,
					DownloadCount: summary.DownloadCount, CreatedAt: summary.CreatedAt, UpdatedAt: summary.UpdatedAt}, setType, entity),
			},
			ItemIDs:      []string{tmdbID},
			CollectionID: collectionID,
		})
	}
	return sets
}
