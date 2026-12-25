package mediaserver

import (
	"aura/cache"
	"aura/config"
	"aura/logging"
	"aura/models"
	"aura/utils"
	"context"
	"fmt"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"time"
)

// Items found on the other media servers are kept for a short time, as the images of a set are applied one at a time
const otherMediaItemMaxAge = 10 * time.Minute

type otherMediaItemKey struct {
	serverID, itemType, tmdbID, libraryTitle, edition string
}

type otherMediaItem struct {
	item    models.MediaItem
	found   bool
	addedAt time.Time
}

var (
	otherMediaItemsMu sync.Mutex
	otherMediaItems   = map[otherMediaItemKey]otherMediaItem{}
)

// Creates the client for a media server that isn't the main one. Replaced in tests.
var newOtherMediaServerClient = NewMediaServerClient

// clearOtherMediaItems forgets the items found on the other media servers
func clearOtherMediaItems() {
	otherMediaItemsMu.Lock()
	defer otherMediaItemsMu.Unlock()
	otherMediaItems = map[otherMediaItemKey]otherMediaItem{}
}

// otherMediaServers returns the enabled media servers that aren't the main one
func otherMediaServers(supported func(server config.Config_MediaServer) bool) []config.Config_MediaServer {
	current := config.Current.Clone()
	var servers []config.Config_MediaServer
	for _, server := range current.MediaServers {
		if server.ID == current.MainMediaServer || !server.Enabled || (supported != nil && !supported(server)) {
			continue
		}
		servers = append(servers, server)
	}
	return servers
}

// mappedLibraries returns the libraries of a media server that match a main server library
func mappedLibraries(server config.Config_MediaServer, mainLibrary string) []string {
	// An empty value means a library doesn't match any main server library
	if mainLibrary == "" {
		return nil
	}
	var libraries []string
	for library, matches := range server.LibraryMap {
		if matches == mainLibrary {
			libraries = append(libraries, library)
		}
	}
	slices.Sort(libraries)
	return libraries
}

// findInLibraryStore finds a main media server item in a library cache, in the given libraries.
// The same edition is used first, then the base item.
func findInLibraryStore(store *cache.MediaServerLibraryCache, libraries []string, mainItem models.MediaItem) (item models.MediaItem, library string, found bool) {
	editions := []string{mainItem.Edition}
	if mainItem.Edition != "" {
		editions = append(editions, "")
	}
	for _, edition := range editions {
		for _, library := range libraries {
			cached, ok := store.GetMediaItemFromSectionByTMDBIDAndEdition(library, mainItem.TMDB_ID, edition)
			if ok && cached.Type == mainItem.Type {
				return *cached, library, true
			}
		}
	}
	return models.MediaItem{}, "", false
}

// FindMediaItemOnMediaServer finds an item of the main media server on another media server, with its full details.
// Only the libraries that match the item's library are searched, for the same edition first and then the base item.
func FindMediaItemOnMediaServer(ctx context.Context, server config.Config_MediaServer, mainItem models.MediaItem) (item models.MediaItem, found bool, Err logging.LogErrorInfo) {
	ctx, logAction := logging.AddSubActionToContext(ctx, fmt.Sprintf("Finding %s on Media Server: %s", utils.MediaItemInText(mainItem), server.Name), logging.LevelDebug)
	defer logAction.Complete()
	// Problems on another media server are warnings
	logAction.FailuresAsWarnings()

	key := otherMediaItemKey{server.ID, mainItem.Type, mainItem.TMDB_ID, mainItem.LibraryTitle, mainItem.Edition}
	otherMediaItemsMu.Lock()
	saved, ok := otherMediaItems[key]
	otherMediaItemsMu.Unlock()
	if ok && time.Since(saved.addedAt) < otherMediaItemMaxAge {
		return saved.item, saved.found, logging.LogErrorInfo{}
	}

	// Search the library cache of the media server
	store := cache.ServerLibraryStore(server.ID)
	item, library, found := findInLibraryStore(store, mappedLibraries(server, mainItem.LibraryTitle), mainItem)

	// Get the full details, which include the seasons and episodes
	if found {
		msClient, Err := newOtherMediaServerClient(&server)
		if Err.Message != "" {
			return item, false, Err
		}
		cached := item
		detailsFound, Err := msClient.GetMediaItemDetails(ctx, &item)
		if isNotFound(Err) && mainItem.Type == "movie" {
			// Replacing a movie's file can give it a new ID
			if item, detailsFound = movieWithNewID(ctx, msClient, store, library, cached); detailsFound {
				Err = logging.LogErrorInfo{}
			}
		}
		if Err.Message != "" {
			return item, false, Err
		}
		found = detailsFound
	}
	logAction.AppendResult("found", found)

	otherMediaItemsMu.Lock()
	otherMediaItems[key] = otherMediaItem{item: item, found: found, addedAt: time.Now()}
	otherMediaItemsMu.Unlock()
	return item, found, logging.LogErrorInfo{}
}

// applyToOtherMediaServers runs apply for the item on every other media server that has it, on all of them at the same time.
// It is logged on its own, so problems on another media server are warnings and don't change the result for the main one.
func applyToOtherMediaServers(ctx context.Context, mainItem models.MediaItem, what string, supported func(server config.Config_MediaServer) bool,
	apply func(ctx context.Context, server config.Config_MediaServer, msClient MediaServerInterface, item *models.MediaItem) logging.LogErrorInfo) {
	servers := otherMediaServers(supported)
	if len(servers) == 0 {
		return
	}

	ctx, ld := logging.CreateLoggingContext(logging.FollowUp(ctx), "Apply to Other Media Servers")
	defer ld.Log()
	logAction := ld.AddAction(fmt.Sprintf("Applying %s to Other Media Servers for %s", what, utils.MediaItemInText(mainItem)), logging.LevelDebug)
	ctx = logging.WithCurrentAction(ctx, logAction)
	defer logAction.Complete()

	// What happened on each media server, logged once they are all done
	outcomes, problems := make([]string, len(servers)), make([]string, len(servers))
	atTheSameTime(ctx, len(servers), func(i int) {
		server := servers[i]
		// Emby, Jellyfin and Silo need the User ID, which is set once aura has connected to the media server.
		// The library refresh already warns when it can't connect.
		if (server.Type == "Emby" || server.Type == "Jellyfin" || server.Type == "Silo") && server.UserID == "" {
			outcomes[i] = "not connected"
			return
		}

		// Replaced below, unless this media server panics
		problems[i] = "something went wrong"
		item, found, Err := FindMediaItemOnMediaServer(ctx, server, mainItem)
		if Err.Message == "" && !found {
			outcomes[i], problems[i] = "not found", ""
			return
		}
		var msClient MediaServerInterface
		if Err.Message == "" {
			msClient, Err = newOtherMediaServerClient(&server)
		}
		if Err.Message == "" {
			Err = apply(ctx, server, msClient, &item)
		}
		outcomes[i], problems[i] = "applied", Err.Message
	})
	for i, server := range servers {
		if problems[i] != "" {
			warnOtherMediaServer(logAction, server, mainItem, what, problems[i])
			continue
		}
		logAction.AppendResult(server.Name, outcomes[i])
	}
}

// atTheSameTime runs do for each number below count at once, and waits for all of them. A panic is logged.
func atTheSameTime(ctx context.Context, count int, do func(i int)) {
	var wg sync.WaitGroup
	for i := range count {
		wg.Go(func() {
			defer func() {
				if r := recover(); r != nil {
					logging.PanicIn(ctx, "Update Media Servers", r, debug.Stack())
				}
			}()
			do(i)
		})
	}
	wg.Wait()
}

// itemInEveryLibrary is the main media server's item, and when that is Silo, the same item in its other libraries,
// as Silo has one item for all of them and shows its images in each
func itemInEveryLibrary(item models.MediaItem) []models.MediaItem {
	items := []models.MediaItem{item}
	if config.Current.MediaServer.Type != "Silo" || item.RatingKey == "" {
		return items
	}
	for _, other := range cache.LibraryStore.GetMediaItemsByRatingKey(item.RatingKey) {
		if other.LibraryTitle != item.LibraryTitle {
			items = append(items, other)
		}
	}
	slices.SortFunc(items[1:], func(a, b models.MediaItem) int { return strings.Compare(a.LibraryTitle, b.LibraryTitle) })
	return items
}

func warnOtherMediaServer(logAction *logging.LogAction, server config.Config_MediaServer, item models.MediaItem, what, message string) {
	logAction.AppendWarning(server.Name, fmt.Sprintf("Could not apply %s to %s: %s", what, utils.MediaItemInText(item), message))
}
