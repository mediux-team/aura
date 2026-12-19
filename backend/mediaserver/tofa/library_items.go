package tofa

import (
	"aura/cache"
	"aura/config"
	"aura/database"
	"aura/logging"
	"aura/models"
	"aura/utils"
	"aura/utils/httpx"
	"context"
	"fmt"
	"strconv"
	"sync"
	"time"
)

// Tofa returns at most 200 items per page
const maxPageSize = 200

// How many item details are asked for at once
const detailWorkers = 8

func (t *Tofa) GetLibrarySectionItems(ctx context.Context, section models.LibrarySection, sectionStartIndex string, limit string) (items []models.MediaItem, totalSize int, fetched int, Err logging.LogErrorInfo) {
	return t.getLibrarySectionItems(ctx, section, sectionStartIndex, limit, false)
}

// GetNewestLibrarySectionItems gets a library's items, newest first
func (t *Tofa) GetNewestLibrarySectionItems(ctx context.Context, section models.LibrarySection, sectionStartIndex string, limit string) (items []models.MediaItem, totalSize int, fetched int, Err logging.LogErrorInfo) {
	return t.getLibrarySectionItems(ctx, section, sectionStartIndex, limit, true)
}

func (t *Tofa) getLibrarySectionItems(ctx context.Context, section models.LibrarySection, sectionStartIndex string, limit string, newestFirst bool) (items []models.MediaItem, totalSize int, fetched int, Err logging.LogErrorInfo) {
	ctx, logAction := logging.AddSubActionToContext(ctx, fmt.Sprintf(
		"Tofa: Fetching Items for Library Section: %s", section.Title,
	), logging.LevelDebug)
	defer logAction.Complete()

	items = []models.MediaItem{}

	if limit == "" {
		limit = "500"
	}
	startIndex, err := strconv.Atoi(sectionStartIndex)
	if err != nil || startIndex < 0 {
		logAction.SetError("Invalid start index", "The start index must be a positive number", map[string]any{"start_index": sectionStartIndex})
		return items, 0, 0, *logAction.Error
	}
	limitCount, err := strconv.Atoi(limit)
	if err != nil || limitCount < 1 {
		logAction.SetError("Invalid limit", "The limit must be a positive number", map[string]any{"limit": limit})
		return items, 0, 0, *logAction.Error
	}

	summaries, totalSize, Err := getMediaPage(ctx, t.Config, section.ID, startIndex, limitCount, newestFirst)
	if Err.Message != "" {
		logAction.SetErrorFromInfo(Err)
		return items, 0, 0, *logAction.Error
	}
	fetched = len(summaries)
	if fetched == 0 {
		if startIndex == 0 {
			logAction.AppendWarning("message", fmt.Sprintf("Library Section '%s' is empty", section.Title))
		}
		return items, totalSize, fetched, logging.LogErrorInfo{}
	}

	// The dates and editions are in each item's details
	syncItemInfo(ctx, t.Config)
	infos, Err := getItemInfos(ctx, t.Config, summaries)
	writeItemInfo(ctx, t.Config)
	if Err.Message != "" {
		// Return an error instead of skipping the items, so they aren't treated as removed
		logAction.SetErrorFromInfo(Err)
		return []models.MediaItem{}, 0, 0, *logAction.Error
	}

	// Saved sets and ignored state for the whole page
	dbStates, dbErr := database.GetLibraryDBStates(ctx, section.Title)
	if dbErr.Message != "" {
		logAction.AppendWarning("db_states_error", dbErr.Message)
	}

	for i, summary := range summaries {
		info := infos[i]
		var item models.MediaItem
		item.RatingKey = summary.ID
		item.Type = map[string]string{"movie": "movie", "tv": "show"}[summary.MediaType]
		item.Title = summary.Title
		item.LibraryTitle = section.Title
		item.Edition = info.Edition
		item.Guids = guidsFromInfo(info)
		item.ContentRating = info.ContentRating
		item.AddedAt = info.AddedAt
		item.UpdatedAt = info.UpdatedAt
		if released, err := time.Parse("2006-01-02", summary.ReleaseDate); err == nil {
			item.ReleasedAt = released.Unix()
			item.Year = released.Year()
		}
		if item.Type == "show" {
			item.SeasonCount, item.EpisodeCount = info.SeasonCount, info.EpisodeCount
		}
		if item.Type == "" {
			logAction.AppendWarning(fmt.Sprintf("skipped '%s'", summary.Title), map[string]string{"type": summary.MediaType})
			continue
		}
		if summary.TMDB_ID <= 0 {
			logAction.AppendWarning("skipped_without_tmdb_id", item.Title)
			cache.AddSkippedItem(ctx, item)
			continue
		}
		item.TMDB_ID = strconv.Itoa(summary.TMDB_ID)

		// Saved sets and ignored state from the database
		database.ApplyDBState(dbStates, &item)

		// Check if Media Item exists in MediUX with a set
		if cache.MediuxItems.CheckItemExists(item.Type, item.TMDB_ID) {
			item.HasMediuxSets = true
		}

		// Only the main media server's items go in the main library cache
		if t.Config.IsMain() {
			cache.LibraryStore.UpdateMediaItem(section.Title, &item)
		}
		items = append(items, item)
	}

	logAction.SetOutcome(utils.LibraryPageOutcome(sectionStartIndex, fetched, len(items), totalSize))
	return items, totalSize, fetched, logging.LogErrorInfo{}
}

// getMediaPage gets a library's items from the start index, using pages that line up with it
func getMediaPage(ctx context.Context, msConfig config.Config_MediaServer, libraryID string, startIndex int, limit int, newestFirst bool) (summaries []TofaMediaSummary, totalSize int, Err logging.LogErrorInfo) {
	summaries = []TofaMediaSummary{}
	pageSize := pageSizeFor(startIndex, limit)
	page := startIndex/pageSize + 1
	for len(summaries) < limit {
		u, err := apiURL(msConfig.URL, "media")
		if err != nil {
			message, help, detail := logging.Error_BaseUrlParsing(err)
			return summaries, 0, logging.LogErrorInfo{Message: message, Help: help, Detail: detail}
		}
		query := u.Query()
		query.Set("library_id", libraryID)
		query.Set("page", strconv.Itoa(page))
		query.Set("per_page", strconv.Itoa(pageSize))
		if newestFirst {
			query.Set("sort", "added")
			query.Set("order", "desc")
		} else {
			query.Set("sort", "title")
			query.Set("order", "asc")
		}
		u.RawQuery = query.Encode()

		_, respBody, Err := makeRequest(ctx, msConfig, u.String(), "GET", nil)
		if Err.Message != "" {
			return summaries, 0, Err
		}
		var mediaPage TofaMediaPage
		Err = httpx.DecodeResponseToJSON(ctx, respBody, &mediaPage, "Tofa Library Section Items Response")
		if Err.Message != "" {
			return summaries, 0, Err
		}
		// Past the last page, Tofa says the total is 0
		if totalSize == 0 {
			totalSize = mediaPage.Total
		}
		summaries = append(summaries, mediaPage.Items...)
		if len(mediaPage.Items) < pageSize || page >= mediaPage.TotalPages {
			break
		}
		page++
	}
	if len(summaries) > limit {
		summaries = summaries[:limit]
	}
	return summaries, totalSize, logging.LogErrorInfo{}
}

// pageSizeFor is the biggest page size up to Tofa's limit that the start index is a multiple of
func pageSizeFor(startIndex int, limit int) int {
	size := min(limit, maxPageSize)
	for a, b := startIndex, size; b != 0; {
		a, b = b, a%b
		size = a
	}
	return max(size, 1)
}

// getItemInfos gets the items' details a few at a time
func getItemInfos(ctx context.Context, msConfig config.Config_MediaServer, summaries []TofaMediaSummary) ([]database.TofaItem, logging.LogErrorInfo) {
	infos := make([]database.TofaItem, len(summaries))
	errs := make([]logging.LogErrorInfo, len(summaries))
	indexes := make(chan int)
	var wg sync.WaitGroup
	for range min(detailWorkers, len(summaries)) {
		wg.Go(func() {
			for i := range indexes {
				infos[i], errs[i] = getItemInfo(ctx, msConfig, summaries[i].ID)
			}
		})
	}
	for i := range summaries {
		indexes <- i
	}
	close(indexes)
	wg.Wait()
	for _, Err := range errs {
		if Err.Message != "" {
			return nil, Err
		}
	}
	return infos, logging.LogErrorInfo{}
}
