package tofa

import (
	"aura/config"
	"aura/database"
	"aura/logging"
	"aura/models"
	"aura/utils/httpx"
	"context"
	"slices"
	"strconv"
	"sync"
)

// Tofa's media list doesn't have the added and updated dates, editions or other IDs, so each item's details are needed.
// They are kept in memory and the database, and Tofa's change list says which items to get again.

type tofaChangesResponse struct {
	LatestRevision   int64 `json:"latest_revision"`
	RequiresFullSync bool  `json:"requires_full_sync"`
	Changes          []struct {
		MediaID string `json:"media_id"`
	} `json:"changes"`
}

type itemInfoStore struct {
	mu       sync.Mutex
	loaded   bool // Saved items read from the database
	revision int64
	synced   bool
	items    map[string]database.TofaItem // Key: Tofa media ID
	unsaved  []database.TofaItem
}

var (
	itemInfoStoresMu sync.Mutex
	itemInfoStores   = map[string]*itemInfoStore{} // Key: media server ID
)

func itemInfoStoreFor(msConfig config.Config_MediaServer) *itemInfoStore {
	itemInfoStoresMu.Lock()
	defer itemInfoStoresMu.Unlock()
	store, found := itemInfoStores[msConfig.ID]
	if !found {
		store = &itemInfoStore{items: map[string]database.TofaItem{}}
		itemInfoStores[msConfig.ID] = store
	}
	return store
}

// loadItemInfo reads the items saved before a restart
func (store *itemInfoStore) loadItemInfo(ctx context.Context, msConfig config.Config_MediaServer) {
	if store.loaded {
		return
	}
	store.loaded = true
	revision, saved, Err := database.GetTofaItems(ctx, msConfig.ID)
	if Err.Message != "" {
		logging.Event(ctx, logging.LevelDebug, "Failed to get the saved Tofa items", map[string]any{"error": Err.Message})
		return
	}
	store.items = make(map[string]database.TofaItem, len(saved))
	for _, item := range saved {
		store.items[item.MediaID] = item
	}
	store.revision = revision
	store.synced = revision > 0
}

// syncItemInfo forgets the items that changed on Tofa since the last time
func syncItemInfo(ctx context.Context, msConfig config.Config_MediaServer) {
	store := itemInfoStoreFor(msConfig)
	store.mu.Lock()
	store.loadItemInfo(ctx, msConfig)
	since := store.revision
	store.mu.Unlock()

	u, err := apiURL(msConfig.URL, "media", "changes")
	if err != nil {
		return
	}
	query := u.Query()
	query.Set("since_revision", strconv.FormatInt(since, 10))
	u.RawQuery = query.Encode()
	_, respBody, Err := makeRequest(ctx, msConfig, u.String(), "GET", nil)
	if Err.Message == "" {
		var changes tofaChangesResponse
		Err = httpx.DecodeResponseToJSON(ctx, respBody, &changes, "Tofa Media Changes Response")
		if Err.Message == "" {
			changedIDs := make([]string, 0, len(changes.Changes))
			for _, change := range changes.Changes {
				changedIDs = append(changedIDs, change.MediaID)
			}
			store.mu.Lock()
			removeAll := changes.RequiresFullSync || !store.synced
			if removeAll {
				store.items = map[string]database.TofaItem{}
				store.unsaved = nil
			}
			for _, id := range changedIDs {
				delete(store.items, id)
			}
			store.unsaved = slices.DeleteFunc(store.unsaved, func(item database.TofaItem) bool {
				return slices.Contains(changedIDs, item.MediaID)
			})
			store.revision = changes.LatestRevision
			store.synced = true
			store.mu.Unlock()

			if Err := database.SyncTofaItems(ctx, msConfig.ID, changes.LatestRevision, changedIDs, removeAll); Err.Message != "" {
				logging.Event(ctx, logging.LevelDebug, "Failed to save Tofa's changed items", map[string]any{"error": Err.Message})
			}
			return
		}
	}

	// Without the change list, every item is asked for again, and the saved ones are checked next time
	logging.Event(ctx, logging.LevelDebug, "Failed to get Tofa's changed items", map[string]any{"error": Err.Message})
	store.mu.Lock()
	store.items = map[string]database.TofaItem{}
	store.unsaved = nil
	store.synced = false
	store.loaded = false
	store.mu.Unlock()
}

// getItemInfo is the item's details aura keeps, from memory or Tofa
func getItemInfo(ctx context.Context, msConfig config.Config_MediaServer, mediaID string) (database.TofaItem, logging.LogErrorInfo) {
	store := itemInfoStoreFor(msConfig)
	store.mu.Lock()
	info, found := store.items[mediaID]
	store.mu.Unlock()
	if found {
		return info, logging.LogErrorInfo{}
	}
	media, Err := getMedia(ctx, msConfig, mediaID)
	if Err.Message != "" {
		return info, Err
	}
	return itemInfoFromMedia(media), logging.LogErrorInfo{}
}

// saveItemInfo keeps the item's details, but only once the change list is known
func saveItemInfo(msConfig config.Config_MediaServer, media TofaMedia) {
	store := itemInfoStoreFor(msConfig)
	store.mu.Lock()
	defer store.mu.Unlock()
	if store.synced && media.ID != "" {
		info := itemInfoFromMedia(media)
		store.items[media.ID] = info
		store.unsaved = append(store.unsaved, info)
	}
}

// writeItemInfo saves the new item details in the database
func writeItemInfo(ctx context.Context, msConfig config.Config_MediaServer) {
	store := itemInfoStoreFor(msConfig)
	store.mu.Lock()
	unsaved := store.unsaved
	store.unsaved = nil
	store.mu.Unlock()
	if Err := database.SaveTofaItems(ctx, msConfig.ID, unsaved); Err.Message != "" {
		logging.Event(ctx, logging.LevelDebug, "Failed to save the Tofa items", map[string]any{"error": Err.Message})
	}
}

func itemInfoFromMedia(media TofaMedia) database.TofaItem {
	info := database.TofaItem{
		MediaID:             media.ID,
		LibraryID:           media.LibraryID,
		Edition:             media.Edition,
		IMDBRating:          media.IMDBRating,
		RottenTomatoesScore: media.RottenTomatoesScore,
		ContentRating:       media.ContentRating,
	}
	ids := map[string]*string{"tmdb": &info.TMDB_ID, "imdb": &info.IMDB_ID, "tvdb": &info.TVDB_ID}
	for _, providerID := range media.ProviderIDs {
		if id, found := ids[providerID.Provider]; found && *id == "" {
			*id = providerID.ProviderID
		}
	}
	if info.TMDB_ID == "" && media.TMDB_ID > 0 {
		info.TMDB_ID = strconv.Itoa(media.TMDB_ID)
	}
	if info.IMDB_ID == "" {
		info.IMDB_ID = media.IMDB_ID
	}
	if !media.AddedAt.IsZero() {
		info.AddedAt = media.AddedAt.Unix()
	}
	if !media.UpdatedAt.IsZero() {
		info.UpdatedAt = media.UpdatedAt.Unix()
	}
	for _, season := range media.Seasons {
		episodes := 0
		for _, episode := range season.Episodes {
			if len(episode.Files) > 0 {
				episodes++
			}
		}
		if episodes > 0 {
			info.SeasonCount++
			info.EpisodeCount += episodes
		}
	}
	return info
}

// guidsFromInfo is the item's provider IDs, with the IMDb and Rotten Tomatoes ratings out of 10
func guidsFromInfo(info database.TofaItem) []models.MediaItemGuid {
	guids := []models.MediaItemGuid{}
	for _, guid := range []models.MediaItemGuid{
		{Provider: "tmdb", ID: info.TMDB_ID},
		{Provider: "imdb", ID: info.IMDB_ID},
		{Provider: "tvdb", ID: info.TVDB_ID},
	} {
		if guid.ID == "" {
			continue
		}
		if guid.Provider == "imdb" && info.IMDBRating > 0 {
			guid.Rating = strconv.FormatFloat(info.IMDBRating, 'f', 1, 64)
		}
		guids = append(guids, guid)
	}
	if info.RottenTomatoesScore > 0 {
		guids = append(guids, models.MediaItemGuid{
			Provider: "rottentomatoes",
			Rating:   strconv.FormatFloat(float64(info.RottenTomatoesScore)/10, 'f', 1, 64),
		})
	}
	return guids
}
