package mediaserver

import (
	"aura/cache"
	"aura/config"
	"aura/database"
	"aura/logging"
	"aura/mediux"
	"aura/models"
	"context"
	"fmt"
	"maps"
	"slices"
)

// Replaced in tests
var (
	collectionMovieIDs      = mediux.CollectionMovieIDs
	listCreatedCollections  = database.ListCreatedCollections
	forgetCreatedCollection = database.DeleteCreatedCollection
)

// AddNewMoviesToCreatedCollections adds new movies to the collections aura created for their TMDB collection, in their library.
// Only collections aura created are changed. MediUX is asked about each new movie, or each collection when there are fewer collections.
func AddNewMoviesToCreatedCollections(ctx context.Context, items []models.MediaItem) (added int) {
	serverID := config.Current.MediaServer.ID
	created, Err := listCreatedCollections(ctx, serverID)
	if Err.Message != "" || len(created) == 0 {
		return 0
	}

	// The new movies of each library, by TMDB ID
	newMovies := map[string]map[string]models.MediaItem{}
	for _, item := range items {
		if item.Type != "movie" || item.TMDB_ID == "" || item.RatingKey == "" {
			continue
		}
		if newMovies[item.LibraryTitle] == nil {
			newMovies[item.LibraryTitle] = map[string]models.MediaItem{}
		}
		newMovies[item.LibraryTitle][item.TMDB_ID] = item
	}
	if len(newMovies) == 0 {
		return 0
	}

	ctx, logAction := logging.AddSubActionToContext(ctx, "Adding New Movies to the Collections aura Created", logging.LevelInfo)
	defer logAction.Complete()

	// The created collections of each library with new movies, with their movies
	byLibrary := map[string][]models.CollectionItem{}
	for _, collection := range created {
		if len(newMovies[collection.LibraryTitle]) == 0 {
			continue
		}

		// The collection's movies, from the media server when aura's collections don't have it, like an empty one
		target := models.CollectionItem{RatingKey: collection.RatingKey, Title: collection.Title, LibraryTitle: collection.LibraryTitle, TMDB_ID: collection.TMDB_ID}
		if cached, found := cache.CollectionsStore.GetCollectionByRatingKey(collection.RatingKey); found {
			target.MediaItems = slices.Clone(cached.MediaItems)
		} else {
			if loadErr := mayBeDeleted(ctx, collection.Title, func(ctx context.Context) logging.LogErrorInfo {
				return loadCollectionMembers(ctx, &target)
			}); loadErr.Message != "" {
				// A collection deleted on the media server is forgotten
				if isNotFound(loadErr) {
					_ = forgetCreatedCollection(ctx, serverID, collection.RatingKey)
					logAction.AppendResult(fmt.Sprintf("forgot_%s", collection.Title), "it's no longer on the media server")
				}
				continue
			}
		}
		target.ChildCount = len(target.MediaItems)
		byLibrary[collection.LibraryTitle] = append(byLibrary[collection.LibraryTitle], target)
	}

	for libraryTitle, collections := range byLibrary {
		inCollection := newMoviesByCollection(ctx, logAction, newMovies[libraryTitle], collections)
		for _, target := range collections {
			toAdd := []models.MediaItem{}
			for _, movie := range inCollection[target.TMDB_ID] {
				if !slices.ContainsFunc(target.MediaItems, func(m models.MediaItem) bool { return m.TMDB_ID == movie.TMDB_ID }) {
					toAdd = append(toAdd, movie)
				}
			}
			if len(toAdd) == 0 {
				continue
			}

			if Err := mayBeDeleted(ctx, target.Title, func(ctx context.Context) logging.LogErrorInfo {
				return addToMovieCollection(ctx, target, toAdd)
			}); Err.Message != "" {
				logAction.AppendWarning(target.Title, Err.Message)
				if isNotFound(Err) {
					_ = forgetCreatedCollection(ctx, serverID, target.RatingKey)
					cache.CollectionsStore.RemoveCollection(target.RatingKey)
				}
				continue
			}
			stored := target
			stored.MediaItems = append(slices.Clone(target.MediaItems), toAdd...)
			stored.ChildCount = len(stored.MediaItems)
			cache.CollectionsStore.UpsertCollection(&stored)
			added += len(toAdd)
			for _, movie := range toAdd {
				logAction.AppendResult(fmt.Sprintf("added_%s", movie.Title), target.Title)
			}
		}
	}
	return added
}

// newMoviesByCollection are the new movies in each collection, by the collection's TMDB ID.
// MediUX is asked about each movie, or about each collection when there are fewer collections.
func newMoviesByCollection(ctx context.Context, logAction *logging.LogAction, movies map[string]models.MediaItem, collections []models.CollectionItem) map[string][]models.MediaItem {
	inCollection := map[string][]models.MediaItem{}
	if len(movies) <= len(collections) {
		wanted := map[string]bool{}
		for _, collection := range collections {
			wanted[collection.TMDB_ID] = true
		}
		movieIDs := slices.Sorted(maps.Keys(movies))
		for _, movieID := range movieIDs {
			collectionID, _, Err := movieCollection(ctx, movieID)
			if Err.Message != "" {
				logAction.AppendWarning(movies[movieID].Title, Err.Message)
				continue
			}
			if wanted[collectionID] {
				inCollection[collectionID] = append(inCollection[collectionID], movies[movieID])
			}
		}
		return inCollection
	}

	for _, collection := range collections {
		if _, done := inCollection[collection.TMDB_ID]; done {
			continue
		}
		movieIDs, Err := collectionMovieIDs(ctx, collection.TMDB_ID)
		if Err.Message != "" {
			logAction.AppendWarning(collection.Title, Err.Message)
			continue
		}
		inCollection[collection.TMDB_ID] = []models.MediaItem{}
		for _, movieID := range movieIDs {
			if movie, isNew := movies[movieID]; isNew {
				inCollection[collection.TMDB_ID] = append(inCollection[collection.TMDB_ID], movie)
			}
		}
	}
	return inCollection
}
