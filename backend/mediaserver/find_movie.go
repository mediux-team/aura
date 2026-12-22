package mediaserver

import (
	"aura/cache"
	"aura/config"
	"aura/logging"
	"aura/models"
	"context"
	"slices"
	"strconv"
)

// newestMoviesSearched is how many of a library's newest movies are searched for one that has a new ID
const newestMoviesSearched = 100

// FindMovieWithFile finds the main media server's movie that has the file, as replacing its file can give it a new ID.
// loaded is the movie's editions that were found with another file. Only editions aura already has are searched,
// the check for new items moves the saved sets to a new one.
func FindMovieWithFile(ctx context.Context, libraryTitle, tmdbID string, hasFile func(models.MediaItem) bool) (movie models.MediaItem, found bool, loaded []models.MediaItem) {
	msClient, Err := newMainMediaServerClient(&config.Current.MediaServer)
	if Err.Message != "" {
		return movie, false, nil
	}
	// The other media servers' movies can have a new ID too
	clearOtherMediaItems()
	// Not logged, as a movie with a new ID isn't found with its old one
	ctx = logging.WithCurrentAction(ctx, nil)

	editions := cache.LibraryStore.GetMediaItemEditionsFromSection(libraryTitle, tmdbID)
	known := map[string]bool{}
	tried := map[string]bool{}
	for _, item := range editions {
		known[item.Edition] = true
		tried[item.RatingKey] = true
		if ok, Err := msClient.GetMediaItemDetails(ctx, &item); Err.Message != "" || !ok {
			continue
		}
		if hasFile(item) {
			return item, true, nil
		}
		loaded = append(loaded, item)
	}

	for _, item := range newestMovies(ctx, msClient, cache.LibraryStore, libraryTitle, tmdbID) {
		if !known[item.Edition] || tried[item.RatingKey] {
			continue
		}
		if ok, Err := msClient.GetMediaItemDetails(ctx, &item); Err.Message != "" || !ok {
			continue
		}
		if hasFile(item) {
			return item, true, nil
		}
		loaded = append(loaded, item)
	}
	return movie, false, loaded
}

// newestMovies is the items for the movie among its library's newest ones
func newestMovies(ctx context.Context, msClient MediaServerInterface, store *cache.MediaServerLibraryCache, libraryTitle, tmdbID string) []models.MediaItem {
	section, found := store.GetSectionByTitle(libraryTitle)
	if !found {
		return nil
	}
	items, _, _, Err := msClient.GetNewestLibrarySectionItems(ctx, models.LibrarySection{LibrarySectionBase: section.LibrarySectionBase}, "0", strconv.Itoa(newestMoviesSearched))
	if Err.Message != "" {
		return nil
	}
	return slices.DeleteFunc(items, func(item models.MediaItem) bool { return item.TMDB_ID != tmdbID })
}

// movieWithNewID gets the details of a movie whose ID is gone from another media server, when it has a new one
func movieWithNewID(ctx context.Context, msClient MediaServerInterface, store *cache.MediaServerLibraryCache, library string, movie models.MediaItem) (item models.MediaItem, found bool) {
	for _, item := range newestMovies(ctx, msClient, store, library, movie.TMDB_ID) {
		if item.Edition != movie.Edition || item.RatingKey == movie.RatingKey {
			continue
		}
		if ok, Err := msClient.GetMediaItemDetails(ctx, &item); Err.Message == "" && ok {
			store.UpdateMediaItem(library, &item)
			return item, true
		}
	}
	return movie, false
}
