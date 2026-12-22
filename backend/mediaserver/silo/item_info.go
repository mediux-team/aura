package silo

import (
	"aura/config"
	"aura/database"
	"aura/logging"
	"aura/utils/httpx"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"sync"
	"time"
)

// Silo's catalog listing does not include provider IDs, so movies are looked up together and shows need their details.
// The provider IDs are kept in memory and saved to the database, so they are not retrieved again after a restart.

type siloItemInfo struct {
	TMDB_ID      string
	IMDB_ID      string
	TVDB_ID      string
	FirstAirDate string
	SeasonCount  int
	EpisodeCount int
	UpdatedAt    time.Time
}

// Item info older than this is retrieved from Silo again
const itemInfoMaxAge = 7 * 24 * time.Hour

// Item info that has not changed is only saved to the database again after this
const itemInfoSaveAge = 24 * time.Hour

var (
	itemInfoMu     sync.RWMutex
	itemInfoStore  = map[string]siloItemInfo{} // Key: Silo Content ID
	itemInfoLoaded bool
)

func getItemInfo(ctx context.Context, msConfig config.Config_MediaServer, contentID string) (itemInfo siloItemInfo, Err logging.LogErrorInfo) {
	// Load the saved item info from the database
	loadItemInfo(ctx)

	// Check if the item info was already retrieved
	itemInfoMu.RLock()
	itemInfo, found := itemInfoStore[contentID]
	itemInfoMu.RUnlock()
	if found && time.Since(itemInfo.UpdatedAt) < itemInfoMaxAge {
		return itemInfo, logging.LogErrorInfo{}
	}

	// Get the Media Item details from Silo, which also saves the item info
	siloResp, Err := getCatalogItemDetail(ctx, msConfig, contentID, "")
	if Err.Message != "" {
		return itemInfo, Err
	}

	itemInfo = siloItemInfo{
		TMDB_ID:      siloResp.TMDB_ID,
		IMDB_ID:      siloResp.IMDB_ID,
		TVDB_ID:      siloResp.TVDB_ID,
		FirstAirDate: siloResp.FirstAirDate,
		SeasonCount:  siloResp.SeasonCount,
		EpisodeCount: siloResp.EpisodeCount,
		UpdatedAt:    time.Now(),
	}
	return itemInfo, logging.LogErrorInfo{}
}

// itemLookupSize is how many items are looked up at once, the most Silo allows
const itemLookupSize = 200

type siloItemLookup struct {
	ContentID string `json:"content_id"`
}

// SiloItemLookupResponse is the items found by a lookup, with only the provider IDs
type SiloItemLookupResponse struct {
	Items []struct {
		ContentID string `json:"content_id"`
		TMDB_ID   string `json:"tmdb_id"`
		IMDB_ID   string `json:"imdb_id"`
		TVDB_ID   string `json:"tvdb_id"`
	} `json:"items"`
}

// lookupMovieInfo gets the info of the movies that need it, many at once. Shows need their details for the season and episode counts.
// getItemInfo gets a movie's details when Silo doesn't return it here.
func lookupMovieInfo(ctx context.Context, msConfig config.Config_MediaServer, catalogItems []SiloCatalogItem) {
	loadItemInfo(ctx)

	needed := []siloItemLookup{}
	itemInfoMu.RLock()
	for _, catalogItem := range catalogItems {
		itemInfo, found := itemInfoStore[catalogItem.ContentID]
		if catalogItem.Type == "movie" && (!found || time.Since(itemInfo.UpdatedAt) >= itemInfoMaxAge) {
			needed = append(needed, siloItemLookup{ContentID: catalogItem.ContentID})
		}
	}
	itemInfoMu.RUnlock()
	if len(needed) == 0 {
		return
	}

	ctx, logAction := logging.AddSubActionToContext(ctx, fmt.Sprintf("Silo: Looking up %d Movies", len(needed)), logging.LevelDebug)
	defer logAction.Complete()

	u, err := apiURL(msConfig.URL, "admin", "catalog", "items", "lookup")
	if err != nil {
		logAction.SetError(logging.Error_BaseUrlParsing(err))
		return
	}
	saved := 0
	for batch := range slices.Chunk(needed, itemLookupSize) {
		body, _ := json.Marshal(map[string]any{"items": batch})
		_, respBody, Err := makeRequest(ctx, msConfig, u.String(), "POST", body)
		if Err.Message != "" {
			// Older versions of Silo don't have the lookup
			logAction.AppendWarning("lookup", "Couldn't look up the movies together, so aura gets them one at a time: "+Err.Message)
			break
		}
		var siloResp SiloItemLookupResponse
		if Err = httpx.DecodeResponseToJSON(ctx, respBody, &siloResp, "Silo Item Lookup Response"); Err.Message != "" {
			break
		}

		now := time.Now()
		items := make([]database.SiloItemIDs, 0, len(siloResp.Items))
		itemInfoMu.Lock()
		for _, item := range siloResp.Items {
			if item.ContentID == "" {
				continue
			}
			itemInfoStore[item.ContentID] = siloItemInfo{TMDB_ID: item.TMDB_ID, IMDB_ID: item.IMDB_ID, TVDB_ID: item.TVDB_ID, UpdatedAt: now}
			items = append(items, database.SiloItemIDs{ContentID: item.ContentID, TMDB_ID: item.TMDB_ID, IMDB_ID: item.IMDB_ID, TVDB_ID: item.TVDB_ID, UpdatedAt: now})
		}
		itemInfoMu.Unlock()
		saved += len(items)

		// If this fails, the item info is still kept in memory
		if Err := database.UpsertSiloItemIDs(ctx, items); Err.Message != "" {
			logging.Event(ctx, logging.LevelDebug, "Failed to save Silo item info to the database", map[string]any{"items": len(items), "error": Err.Message})
		}
	}
	logAction.SetOutcomef("%d of %d movies found", saved, len(needed))
}

func loadItemInfo(ctx context.Context) {
	itemInfoMu.Lock()
	defer itemInfoMu.Unlock()
	if itemInfoLoaded {
		return
	}

	// If the database is not ready yet, try again next time
	savedItems, Err := database.GetAllSiloItemIDs(ctx)
	if Err.Message != "" {
		return
	}

	for _, savedItem := range savedItems {
		// Keep any item info that was retrieved before the database was loaded
		if _, exists := itemInfoStore[savedItem.ContentID]; exists {
			continue
		}
		itemInfoStore[savedItem.ContentID] = siloItemInfo{
			TMDB_ID:      savedItem.TMDB_ID,
			IMDB_ID:      savedItem.IMDB_ID,
			TVDB_ID:      savedItem.TVDB_ID,
			FirstAirDate: savedItem.FirstAirDate,
			SeasonCount:  savedItem.SeasonCount,
			EpisodeCount: savedItem.EpisodeCount,
			UpdatedAt:    savedItem.UpdatedAt,
		}
	}
	itemInfoLoaded = true
}

func saveItemInfo(ctx context.Context, siloResp SiloCatalogItemDetailResponse) {
	if siloResp.ContentID == "" {
		return
	}
	itemInfo := siloItemInfo{
		TMDB_ID:      siloResp.TMDB_ID,
		IMDB_ID:      siloResp.IMDB_ID,
		TVDB_ID:      siloResp.TVDB_ID,
		FirstAirDate: siloResp.FirstAirDate,
		SeasonCount:  siloResp.SeasonCount,
		EpisodeCount: siloResp.EpisodeCount,
		UpdatedAt:    time.Now(),
	}

	// Only save the item info if it is new, has changed, or was saved a while ago
	itemInfoMu.Lock()
	existing, found := itemInfoStore[siloResp.ContentID]
	unchanged := found &&
		existing.TMDB_ID == itemInfo.TMDB_ID &&
		existing.IMDB_ID == itemInfo.IMDB_ID &&
		existing.TVDB_ID == itemInfo.TVDB_ID &&
		existing.FirstAirDate == itemInfo.FirstAirDate &&
		existing.SeasonCount == itemInfo.SeasonCount &&
		existing.EpisodeCount == itemInfo.EpisodeCount &&
		time.Since(existing.UpdatedAt) < itemInfoSaveAge
	if unchanged {
		itemInfoMu.Unlock()
		return
	}
	itemInfoStore[siloResp.ContentID] = itemInfo
	itemInfoMu.Unlock()

	// Save the item info to the database
	// If this fails, the item info is still kept in memory
	Err := database.UpsertSiloItemIDs(ctx, []database.SiloItemIDs{{
		ContentID:    siloResp.ContentID,
		TMDB_ID:      itemInfo.TMDB_ID,
		IMDB_ID:      itemInfo.IMDB_ID,
		TVDB_ID:      itemInfo.TVDB_ID,
		FirstAirDate: itemInfo.FirstAirDate,
		SeasonCount:  itemInfo.SeasonCount,
		EpisodeCount: itemInfo.EpisodeCount,
		UpdatedAt:    itemInfo.UpdatedAt,
	}})
	if Err.Message != "" {
		logging.Event(ctx, logging.LevelDebug, "Failed to save Silo item info to the database", map[string]any{"content_id": siloResp.ContentID, "error": Err.Message})
	}
}
