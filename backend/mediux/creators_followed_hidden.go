package mediux

import (
	"aura/database"
	"aura/logging"
	"aura/models"
	"context"
	"net/url"
	"slices"
	"strconv"
	"sync"
	"time"
)

// How often to check MediUX for changes
const followHideMaxAge = 5 * time.Minute

// The most relationships MediUX sends in a page
const relationshipsPerPage = 100

type apiRelationship struct {
	Kind   string `json:"kind"` // follow or hide
	Target struct {
		ID       string    `json:"id"`
		Username string    `json:"username"`
		Avatar   *apiImage `json:"avatar"`
	} `json:"target"`
}

var (
	followHideMu       sync.Mutex
	followHideCreators []models.MediuxCreatorInfo
	followHideFetched  time.Time
	fetchFollowingHide = fetchFollowedAndHiddenCreators
)

// GetFollowedAndHiddenCreators keeps using the last complete list if MediUX signs aura out or a refresh fails.
func GetFollowedAndHiddenCreators(ctx context.Context) ([]models.MediuxCreatorInfo, logging.LogErrorInfo) {
	followHideMu.Lock()
	defer followHideMu.Unlock()

	if !followHideFetched.IsZero() && time.Since(followHideFetched) < followHideMaxAge {
		return slices.Clone(followHideCreators), logging.LogErrorInfo{}
	}

	ctx, action := logging.AddSubActionToContext(ctx, "Updating Followed and Hidden Creators", logging.LevelDebug)
	defer action.Complete()
	if followHideCreators == nil {
		saved, Err := database.GetMediuxRelationships(ctx)
		if Err.Message != "" {
			action.AppendWarning("reading_saved_creators", Err.Message)
		}
		followHideCreators = saved
	}
	if followHideCreators != nil {
		// A failed request must not turn a response with saved creators into an HTTP error.
		action.FailuresAsWarnings()
	}

	creators, Err := fetchFollowingHide(ctx)
	switch {
	case Err.Message != "" && followHideCreators == nil:
		return nil, Err
	case Err.Message != "" || creators == nil:
		action.SetOutcomef("using %d saved creators", len(followHideCreators))
		if followHideCreators == nil {
			followHideCreators = []models.MediuxCreatorInfo{}
		}
	default:
		if Err := database.SaveMediuxRelationships(ctx, creators); Err.Message != "" {
			action.AppendWarning("saving_creators", Err.Message)
		}
		followHideCreators = creators
	}
	followHideFetched = time.Now()
	return slices.Clone(followHideCreators), logging.LogErrorInfo{}
}

// Called with followHideMu held when the account changes.
func clearFollowedAndHidden() {
	followHideCreators, followHideFetched = nil, time.Time{}
}

// A nil list means there was no authenticated result. Only a complete response can clear the saved list.
func fetchFollowedAndHiddenCreators(ctx context.Context) ([]models.MediuxCreatorInfo, logging.LogErrorInfo) {
	ctx, logAction := logging.AddSubActionToContext(ctx, "Fetching Followed and Hidden Creators", logging.LevelDebug)
	defer logAction.Complete()

	creators := []models.MediuxCreatorInfo{}
	after := ""
	for {
		query := url.Values{"limit": {strconv.Itoa(relationshipsPerPage)}}
		if after != "" {
			query.Set("after", after)
		}
		var page []apiRelationship
		var meta struct {
			NextCursor *string `json:"nextCursor"`
		}
		signedIn, Err := getAccountAPI(ctx, "/relationships?"+query.Encode(), &page, &meta)
		if Err.Message != "" {
			logAction.SetErrorFromInfo(Err)
			return nil, *logAction.Error
		}
		if !signedIn {
			logAction.AppendResult("skipped", "aura isn't signed in to MediUX")
			return nil, logging.LogErrorInfo{}
		}
		hasNext := meta.NextCursor != nil && *meta.NextCursor != ""
		if page == nil || (hasNext && (len(page) == 0 || *meta.NextCursor == after)) {
			logAction.SetError("MediUX returned an incomplete list of creators", "Try again later", nil)
			return nil, *logAction.Error
		}
		for _, relationship := range page {
			creator := models.MediuxCreatorInfo{
				ID:       relationship.Target.ID,
				Username: relationship.Target.Username,
				Follow:   relationship.Kind == "follow",
				Hide:     relationship.Kind == "hide",
			}
			if relationship.Target.Avatar != nil {
				creator.Avatar = relationship.Target.Avatar.ID
			}
			creators = append(creators, creator)
		}
		if !hasNext {
			break
		}
		after = *meta.NextCursor
	}
	logAction.AppendResult("creators", len(creators))
	return creators, logging.LogErrorInfo{}
}
