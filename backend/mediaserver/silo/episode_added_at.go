package silo

import (
	"aura/logging"
	"aura/utils/httpx"
	"context"
	"strconv"
	"time"
)

// episodePageSize is how many episodes are asked for at once, the most Silo allows
const episodePageSize = 200

// SiloEpisodeDatesResponse is a page of a library's episodes, with only the fields needed for their added dates
type SiloEpisodeDatesResponse struct {
	Items []struct {
		SeriesID string    `json:"series_id"`
		AddedAt  time.Time `json:"added_at"` // When Silo first saw the episode in the library
	} `json:"items"`
	Page struct {
		NextCursor string `json:"next_cursor"`
		HasMore    bool   `json:"has_more"`
	} `json:"page"`
}

// latestEpisodeAddedAt gets when each show's newest episode was added to the library, by the show's content ID.
// It's asked for once, on the library's first page, and kept for its other pages.
func (s *Silo) latestEpisodeAddedAt(ctx context.Context, sectionID string, startIndex int) (map[string]int64, logging.LogErrorInfo) {
	if kept, ok := s.episodeAddedAt[sectionID]; ok && startIndex != 0 {
		return kept, logging.LogErrorInfo{}
	}
	latest, Err := s.fetchLatestEpisodeAddedAt(ctx, sectionID)
	if Err.Message != "" {
		return nil, Err
	}
	if s.episodeAddedAt == nil {
		s.episodeAddedAt = map[string]map[string]int64{}
	}
	s.episodeAddedAt[sectionID] = latest
	return latest, logging.LogErrorInfo{}
}

func (s *Silo) fetchLatestEpisodeAddedAt(ctx context.Context, sectionID string) (map[string]int64, logging.LogErrorInfo) {
	ctx, logAction := logging.AddSubActionToContext(ctx, "Silo: Fetching Episode Added Dates", logging.LevelDebug)
	defer logAction.Complete()

	latest := map[string]int64{}
	episodes := 0
	cursor := ""
	for {
		// Construct the URL for the Silo server API request
		u, err := apiURL(s.Config.URL, "admin", "catalog", "items")
		if err != nil {
			logAction.SetError(logging.Error_BaseUrlParsing(err))
			return nil, *logAction.Error
		}
		query := u.Query()
		query.Set("library_id", sectionID)
		query.Set("type", "episode")
		query.Set("limit", strconv.Itoa(episodePageSize))
		if cursor != "" {
			query.Set("cursor", cursor)
		}
		u.RawQuery = query.Encode()

		// Make the HTTP Request to Silo
		_, respBody, Err := makeRequest(ctx, s.Config, u.String(), "GET", nil)
		if Err.Message != "" {
			logAction.SetErrorFromInfo(Err)
			return nil, *logAction.Error
		}

		// Decode the Response
		var siloResp SiloEpisodeDatesResponse
		Err = httpx.DecodeResponseToJSON(ctx, respBody, &siloResp, "Silo Episode Dates Response")
		if Err.Message != "" {
			return nil, Err
		}
		for _, episode := range siloResp.Items {
			if !episode.AddedAt.IsZero() {
				latest[episode.SeriesID] = max(latest[episode.SeriesID], episode.AddedAt.Unix())
			}
		}
		episodes += len(siloResp.Items)

		if !siloResp.Page.HasMore || siloResp.Page.NextCursor == "" || len(siloResp.Items) == 0 {
			break
		}
		cursor = siloResp.Page.NextCursor
	}

	logAction.SetOutcomef("%d episodes, %d shows", episodes, len(latest))
	return latest, logging.LogErrorInfo{}
}
