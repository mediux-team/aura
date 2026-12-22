package mediaserver

import (
	"aura/cache"
	"aura/config"
	"aura/logging"
	"aura/models"
	"aura/utils"
	"aura/utils/httpx"
	"context"
	"fmt"
	"sync"
	"time"
)

// newEpisodeLister is a media server that can list the shows with episodes added since a time.
// It returns when each show's newest episode was added, by the show's rating key.
type newEpisodeLister interface {
	ShowsWithNewEpisodes(ctx context.Context, section models.LibrarySection, since time.Time) (map[string]int64, logging.LogErrorInfo)
}

// An episode can show up in the library a while after its added date, so each check also looks at the hour before the last one
const newEpisodesOverlap = time.Hour

// How far back the first check after aura starts looks, the Auto Download job finds older ones
const newEpisodesFirstCheck = 24 * time.Hour

var newEpisodes = struct {
	sync.Mutex
	lastCheck map[string]time.Time // Key: media server ID|library
	found     map[string]int64     // The newest episode already found, key: media server ID|library|rating key
}{lastCheck: map[string]time.Time{}, found: map[string]int64{}}

// CheckForNewEpisodes returns the main media server's shows with episodes added since the last check.
// Only Silo can list them.
func CheckForNewEpisodes(ctx context.Context, now time.Time) (shows []models.MediaItem) {
	server := config.Current.MediaServer
	if server.Type != "Silo" || CurrentLibraryProgress().Running || cache.LibraryStore.IsEmpty() {
		return nil
	}

	ctx, logAction := logging.AddSubActionToContext(ctx, "Checking for New Episodes", logging.LevelInfo)
	defer logAction.Complete()

	msClient, Err := NewMediaServerClient(&server)
	if Err.Message != "" {
		logAction.SetErrorFromInfo(Err)
		return nil
	}
	lister, ok := msClient.(newEpisodeLister)
	if !ok {
		return nil
	}

	newEpisodes.Lock()
	defer newEpisodes.Unlock()
	// The media server's list of libraries is asked for once
	ctx = httpx.WithReusedResponses(ctx)
	names := []string{}
	for _, section := range server.Libraries {
		found, Err := msClient.GetLibrarySectionDetails(ctx, &section)
		if Err.Message != "" || !found || section.Type == "movie" {
			continue
		}

		libraryKey := server.ID + "|" + section.Title
		since := now.Add(-newEpisodesFirstCheck)
		if last, ok := newEpisodes.lastCheck[libraryKey]; ok {
			since = last.Add(-newEpisodesOverlap)
		}
		latest, Err := lister.ShowsWithNewEpisodes(ctx, section, since)
		if Err.Message != "" {
			// The next check looks from the same time again
			logAction.AppendWarning(fmt.Sprintf("%s_error", section.Title), Err.Message)
			continue
		}
		newEpisodes.lastCheck[libraryKey] = now

		for ratingKey, addedAt := range latest {
			key := libraryKey + "|" + ratingKey
			if newEpisodes.found[key] >= addedAt {
				continue
			}
			// A show aura doesn't have yet is looked for again while its episodes are in the next check's window
			show, ok := cache.LibraryStore.GetMediaItemFromSectionByRatingKey(section.Title, ratingKey)
			if !ok || show == nil {
				continue
			}
			newEpisodes.found[key] = addedAt
			shows = append(shows, *show)
			names = append(names, utils.MediaItemInfo(*show))
		}
	}
	// Episodes older than the next check's window aren't needed
	for key, addedAt := range newEpisodes.found {
		if addedAt < now.Add(-newEpisodesFirstCheck).Unix() {
			delete(newEpisodes.found, key)
		}
	}

	if len(shows) == 0 {
		logAction.Done("no new episodes")
		return nil
	}
	logAction.AppendResult("shows", names)
	logAction.SetOutcomef("%d shows with new episodes", len(shows))
	return shows
}
