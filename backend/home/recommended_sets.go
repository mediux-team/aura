package home

import (
	"aura/cache"
	"aura/database"
	"aura/library"
	"aura/logging"
	"aura/mediaserver"
	"aura/models"
	"context"
	"slices"
	"sort"
	"strings"
	"time"
)

// RecommendedSets are sets on MediUX with images of types your saved items are missing
type RecommendedSets struct {
	Sets    []RecommendedSet `json:"sets"`
	Total   int              `json:"total"` // The sets matching the query, on every page
	Page    int              `json:"page"`
	PerPage int              `json:"per_page"`
}

// RecommendedSet is a set that has images of types the item is missing
type RecommendedSet struct {
	Item         library.Item      `json:"item"`
	SetID        string            `json:"set_id"`
	SetTitle     string            `json:"set_title"`
	SetType      string            `json:"set_type"` // movie, show or collection
	SetCreator   string            `json:"set_creator"`
	Fills        []string          `json:"fills"`         // The missing image types the set has, like logo
	FavoriteRank int               `json:"favorite_rank"` // From 1 for the best favorite creator, 0 when the creator isn't one
	UpdatedAt    time.Time         `json:"updated_at,omitzero"`
	FoundAt      time.Time         `json:"found_at"` // When aura first found the set fills a missing type
	Image        *models.ImageFile `json:"image,omitempty"`
}

// RecommendedSetsQuery filters and pages the recommended sets
type RecommendedSetsQuery struct {
	Library   string // Only items in this library
	ImageType string // Only sets that fill this image type
	SetType   string // Only movie, show or collection sets
	Creator   string // Only creators whose username has this text
	Favorites bool   // Only sets by favorite creators
	Page      int
	PerPage   int
}

// For tests
var (
	listRecommendedSets = database.ListRecommendedSets
	allSavedSets        = database.AllSavedSets
)

// GetRecommendedSets is the recommended sets that still fill a missing type, favorite creators first, then the sets that
// fill the most types, then the newest
func GetRecommendedSets(ctx context.Context, query RecommendedSetsQuery) (result RecommendedSets, Err logging.LogErrorInfo) {
	ctx, logAction := logging.AddSubActionToContext(ctx, "Getting the Recommended Sets", logging.LevelDebug)
	defer logAction.Complete()

	if query.Page < 1 {
		query.Page = 1
	}
	if query.PerPage < 1 {
		query.PerPage = newSetsLimit
	}
	result = RecommendedSets{Sets: []RecommendedSet{}, Page: query.Page, PerPage: query.PerPage}

	kept, Err := listRecommendedSets(ctx)
	if Err.Message != "" {
		logAction.SetErrorFromInfo(Err)
		return result, Err
	}
	// The saved sets now, a set saved or a type filled since the last check is left out
	saved, Err := allSavedSets(ctx)
	if Err.Message != "" {
		logAction.SetErrorFromInfo(Err)
		return result, Err
	}

	creator := strings.ToLower(strings.TrimSpace(query.Creator))
	for _, set := range kept {
		if query.Library != "" && set.LibraryTitle != query.Library {
			continue
		}
		if (query.SetType != "" && set.SetType != query.SetType) || (creator != "" && !strings.Contains(strings.ToLower(set.Creator), creator)) {
			continue
		}
		if query.Favorites && favoriteRank(set.Creator) == 0 {
			continue
		}
		itemSets := saved[set.ItemKey]
		if hasSavedSet(itemSets, set.SetID) {
			continue
		}
		item, found := cache.LibraryStore.GetMediaItemFromSectionByTMDBIDAndEdition(set.LibraryTitle, set.TMDB_ID, set.Edition)
		if !found {
			continue
		}
		missing := mediaserver.MissingTypes(*item, itemSets)
		fills := slices.DeleteFunc(slices.Clone(set.Fills), func(imageType string) bool { return !missing.Has(imageType) })
		if len(fills) == 0 || (query.ImageType != "" && !slices.Contains(fills, query.ImageType)) {
			continue
		}
		result.Sets = append(result.Sets, RecommendedSet{
			Item:         library.ItemOf(item),
			SetID:        set.SetID,
			SetTitle:     set.SetTitle,
			SetType:      set.SetType,
			SetCreator:   set.Creator,
			Fills:        fills,
			FavoriteRank: favoriteRank(set.Creator),
			UpdatedAt:    set.SetUpdatedAt,
			FoundAt:      set.FoundAt,
			Image:        set.Image,
		})
	}

	sort.SliceStable(result.Sets, func(i, j int) bool {
		a, b := result.Sets[i], result.Sets[j]
		if (a.FavoriteRank > 0) != (b.FavoriteRank > 0) {
			return a.FavoriteRank > 0
		}
		if a.FavoriteRank != b.FavoriteRank {
			return a.FavoriteRank < b.FavoriteRank
		}
		if len(a.Fills) != len(b.Fills) {
			return len(a.Fills) > len(b.Fills)
		}
		if !a.UpdatedAt.Equal(b.UpdatedAt) {
			return a.UpdatedAt.After(b.UpdatedAt)
		}
		return a.SetID < b.SetID
	})
	result.Total = len(result.Sets)
	start := min((query.Page-1)*query.PerPage, result.Total)
	result.Sets = result.Sets[start:min(start+query.PerPage, result.Total)]
	logAction.SetOutcomef("%d recommended sets", result.Total)
	return result, logging.LogErrorInfo{}
}
