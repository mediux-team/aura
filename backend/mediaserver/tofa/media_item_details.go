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
	"path"
	"sort"
	"strconv"
	"strings"
	"time"
)

func (t *Tofa) GetMediaItemDetails(ctx context.Context, item *models.MediaItem) (found bool, Err logging.LogErrorInfo) {
	ctx, logAction := logging.AddSubActionToContext(ctx, fmt.Sprintf(
		"Tofa: Fetching Full Info for %s", utils.MediaItemInText(*item),
	), logging.LevelDebug)
	defer logAction.Complete()

	oldRatingKey := item.RatingKey

	media, Err := getMedia(ctx, t.Config, item.RatingKey)
	if Err.Message != "" {
		// Tofa gives the item a new ID when it's added again, so look for it by its TMDB ID
		if !isNotFoundError(Err) || item.TMDB_ID == "" {
			logAction.SetErrorFromInfo(Err)
			return false, *logAction.Error
		}
		mediaID, searchErr := t.findMediaIDByTMDBID(ctx, item)
		if searchErr.Message != "" {
			logAction.SetErrorFromInfo(searchErr)
			return false, *logAction.Error
		}
		logAction.AppendResult("media_id_changed", map[string]any{"old": item.RatingKey, "new": mediaID})
		media, Err = getMedia(ctx, t.Config, mediaID)
		if Err.Message != "" {
			logAction.SetErrorFromInfo(Err)
			return false, *logAction.Error
		}
	}

	applyMediaToItem(media, item)
	if item.TMDB_ID == "" {
		logAction.SetError("No TMDB ID found for the media item", "Ensure the media item is matched in Tofa",
			map[string]any{
				"rating_key":     item.RatingKey,
				"library_title":  item.LibraryTitle,
				"title":          item.Title,
				"provider_guids": item.Guids,
			})
		return false, *logAction.Error
	}

	// Check if Media Item exists in DB
	ignored, ignoredMode, sets, logErr := database.CheckIfMediaItemExists(ctx, item.TMDB_ID, item.LibraryTitle, item.Edition)
	if logErr.Message != "" {
		logAction.AppendWarning("message", "Failed to check if media item exists in database")
		logAction.AppendWarning("error", logErr)
	}
	if !ignored {
		item.DBSavedSets = sets
		item.IgnoredInDB = false
		item.IgnoredMode = ""
	} else {
		item.DBSavedSets = []models.DBSavedSet{}
		item.IgnoredInDB = true
		item.IgnoredMode = ignoredMode
	}

	// Check if Media Item exists in MediUX with a set
	if cache.MediuxItems.CheckItemExists(item.Type, item.TMDB_ID) {
		item.HasMediuxSets = true
	}

	// Only the main media server's items go in the main library cache and the DB
	if t.Config.IsMain() {
		cache.LibraryStore.UpdateMediaItem(item.LibraryTitle, item)
		updateErr := database.UpdateMediaItemOnServer(ctx, item.TMDB_ID, item.LibraryTitle, item.Edition, true)
		if updateErr.Message != "" {
			logAction.AppendWarning("update_on_server_error", updateErr.Message)
		}
		// Tofa gave the item a new ID, so the saved sets use the new one
		if item.RatingKey != oldRatingKey {
			if updateErr := database.UpdateMediaItem(ctx, *item); updateErr.Message != "" {
				logAction.AppendWarning("update_rating_key_error", updateErr.Message)
			}
		}
	}

	logAction.SetOutcome(utils.MediaItemContents(*item))
	return true, logging.LogErrorInfo{}
}

// applyMediaToItem fills in the item from Tofa's details
func applyMediaToItem(media TofaMedia, item *models.MediaItem) {
	item.RatingKey = media.ID
	item.Type = map[string]string{"movie": "movie", "tv": "show"}[media.MediaType]
	item.Title = media.Title
	item.Summary = media.Overview
	item.ContentRating = media.ContentRating
	item.Edition = media.Edition
	if released, err := time.Parse("2006-01-02", media.ReleaseDate); err == nil {
		item.ReleasedAt = released.Unix()
		item.Year = released.Year()
	}
	if !media.AddedAt.IsZero() {
		item.AddedAt = media.AddedAt.Unix()
	}
	if !media.UpdatedAt.IsZero() {
		item.UpdatedAt = media.UpdatedAt.Unix()
	}
	item.Guids = guidsFromInfo(itemInfoFromMedia(media))
	item.TMDB_ID = ""
	for _, guid := range item.Guids {
		if guid.Provider == "tmdb" {
			item.TMDB_ID = guid.ID
		}
	}

	switch item.Type {
	case "movie":
		item.Series = nil
		if len(media.Files) > 0 {
			file := media.Files[0]
			item.Movie = &models.MediaItemMovie{File: models.MediaItemFile{
				Path:     file.FilePath,
				Size:     file.FileSize,
				Duration: file.DurationMS,
			}}
		}
	case "show":
		item.Movie = nil
		item.Series = seriesFromMedia(media)
	}
}

// seriesFromMedia is the show's seasons and episodes that have files
func seriesFromMedia(media TofaMedia) *models.MediaItemSeries {
	series := &models.MediaItemSeries{Seasons: []models.MediaItemSeason{}}
	for _, tofaSeason := range media.Seasons {
		season := models.MediaItemSeason{
			RatingKey:    tofaSeason.ID,
			SeasonNumber: tofaSeason.SeasonNumber,
			Title:        tofaSeason.Title,
			Episodes:     []models.MediaItemEpisode{},
		}
		for _, tofaEpisode := range tofaSeason.Episodes {
			if len(tofaEpisode.Files) == 0 {
				continue
			}
			file := tofaEpisode.Files[0]
			season.Episodes = append(season.Episodes, models.MediaItemEpisode{
				RatingKey:     tofaEpisode.ID,
				Title:         tofaEpisode.Title,
				SeasonNumber:  tofaSeason.SeasonNumber,
				EpisodeNumber: tofaEpisode.EpisodeNumber,
				File: models.MediaItemFile{
					Path:     file.FilePath,
					Size:     file.FileSize,
					Duration: file.DurationMS,
				},
			})
			if series.Location == "" {
				series.Location = showFolder(file.FilePath)
			}
		}
		if len(season.Episodes) == 0 {
			continue
		}
		sort.Slice(season.Episodes, func(i, j int) bool {
			return season.Episodes[i].EpisodeNumber < season.Episodes[j].EpisodeNumber
		})
		series.Seasons = append(series.Seasons, season)
		series.EpisodeCount += len(season.Episodes)
	}
	sort.Slice(series.Seasons, func(i, j int) bool {
		return series.Seasons[i].SeasonNumber < series.Seasons[j].SeasonNumber
	})
	series.SeasonCount = len(series.Seasons)
	return series
}

// showFolder is the show's folder from an episode's file, above its season folder
func showFolder(episodePath string) string {
	if episodePath == "" {
		return ""
	}
	folder := path.Dir(episodePath)
	name := strings.ToLower(path.Base(folder))
	if strings.HasPrefix(name, "season") || name == "specials" {
		folder = path.Dir(folder)
	}
	return folder
}

func getMedia(ctx context.Context, msConfig config.Config_MediaServer, mediaID string) (media TofaMedia, Err logging.LogErrorInfo) {
	u, err := apiURL(msConfig.URL, "media", mediaID)
	if err != nil {
		message, help, detail := logging.Error_BaseUrlParsing(err)
		return media, logging.LogErrorInfo{Message: message, Help: help, Detail: detail}
	}
	_, respBody, Err := makeRequest(ctx, msConfig, u.String(), "GET", nil)
	if Err.Message != "" {
		return media, Err
	}
	Err = httpx.DecodeResponseToJSON(ctx, respBody, &media, "Tofa Media Item Details Response")
	if Err.Message != "" {
		return media, Err
	}
	saveItemInfo(msConfig, media)
	return media, logging.LogErrorInfo{}
}

// findMediaIDByTMDBID finds the item in its library by its TMDB ID
func (t *Tofa) findMediaIDByTMDBID(ctx context.Context, item *models.MediaItem) (mediaID string, Err logging.LogErrorInfo) {
	ctx, logAction := logging.AddSubActionToContext(ctx, fmt.Sprintf(
		"Tofa: Searching for %s by TMDB ID", utils.MediaItemInText(*item),
	), logging.LevelDebug)
	defer logAction.Complete()

	libraryID, Err := t.libraryID(ctx, item.LibraryTitle)
	if Err.Message != "" {
		logAction.SetErrorFromInfo(Err)
		return "", *logAction.Error
	}

	// Tofa finds one item by TMDB ID, which may be in another library
	u, err := apiURL(t.Config.URL, "media", "by-tmdb", item.TMDB_ID)
	if err != nil {
		logAction.SetError(logging.Error_BaseUrlParsing(err))
		return "", *logAction.Error
	}
	query := u.Query()
	query.Set("media_type", map[string]string{"movie": "movie", "show": "tv"}[item.Type])
	u.RawQuery = query.Encode()
	_, respBody, Err := makeRequest(ctx, t.Config, u.String(), "GET", nil)
	if Err.Message == "" {
		var byTMDB TofaByTMDBResponse
		if Err = httpx.DecodeResponseToJSON(ctx, respBody, &byTMDB, "Tofa By TMDB Response"); Err.Message == "" && byTMDB.MediaID != "" {
			if media, Err := getMedia(ctx, t.Config, byTMDB.MediaID); Err.Message == "" && media.LibraryID == libraryID && media.Edition == item.Edition {
				return media.ID, logging.LogErrorInfo{}
			}
		}
	} else if !isNotFoundError(Err) {
		logAction.SetErrorFromInfo(Err)
		return "", *logAction.Error
	}

	// Otherwise look through the library
	for start := 0; ; start += maxPageSize {
		summaries, total, Err := getMediaPage(ctx, t.Config, libraryID, start, maxPageSize, false)
		if Err.Message != "" {
			logAction.SetErrorFromInfo(Err)
			return "", *logAction.Error
		}
		for _, summary := range summaries {
			if strconv.Itoa(summary.TMDB_ID) != item.TMDB_ID {
				continue
			}
			info, Err := getItemInfo(ctx, t.Config, summary.ID)
			if Err.Message == "" && info.Edition == item.Edition {
				return summary.ID, logging.LogErrorInfo{}
			}
		}
		if len(summaries) < maxPageSize || start+maxPageSize >= total {
			break
		}
	}

	logAction.SetError("Media item not found on Tofa server", "The item may have been removed from the Tofa server",
		map[string]any{
			"rating_key":    item.RatingKey,
			"tmdb_id":       item.TMDB_ID,
			"title":         item.Title,
			"library_title": item.LibraryTitle,
		})
	return "", *logAction.Error
}
