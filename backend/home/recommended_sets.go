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

	"golang.org/x/text/collate"
	"golang.org/x/text/language"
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
	FoundAt      time.Time         `json:"found_at"`            // When aura first found the set fills a missing type
	Image        *models.ImageFile `json:"image,omitempty"`     // An image of a missing type it fills, or its cover for sets found before v1.1.6
	Dismissed    string            `json:"dismissed,omitempty"` // How it was dismissed: set, until_updated or item. Empty when it isn't.
}

// SortByTitle orders the sets by their item's title
const SortByTitle = "title"

// The ways to dismiss a recommended set
const (
	DismissSet          = "set"           // Hide the set
	DismissUntilUpdated = "until_updated" // Hide the set until its creator updates it on MediUX
	DismissItem         = "item"          // Hide every set of the item, now and later
)

// RecommendedSetsQuery filters and pages the recommended sets
type RecommendedSetsQuery struct {
	Library   string // Only items in this library
	ImageType string // Only sets that fill this image type
	SetType   string // Only movie, show or collection sets
	Creator   string // Only creators whose username has this text
	Search    string // Part of the item's or set's title
	Favorites bool   // Only sets by favorite creators
	Watched   bool   // Only items you're notified about new sets for
	Dismissed bool   // Only the dismissed sets, instead of leaving them out
	Sort      string // SortByTitle keeps each item's sets together, by item title. Otherwise favorite creators first.
	Page      int
	PerPage   int
}

// For tests
var (
	listRecommendedSets = database.ListRecommendedSets
	allSavedSets        = database.AllSavedSets
	listDismissals      = database.ListRecommendationDismissals
	listWatchedItems    = database.ListWatchedItems
	dismissRecommended  = database.DismissRecommendation
	restoreRecommended  = database.RestoreRecommendation
)

// dismissals are the dismissed recommendations, by item and by item and set
type dismissals struct {
	items map[database.ItemKey]bool
	sets  map[database.ItemKey]map[string]database.RecommendationDismissal
}

func loadDismissals(ctx context.Context) (dismissals, logging.LogErrorInfo) {
	d := dismissals{items: map[database.ItemKey]bool{}, sets: map[database.ItemKey]map[string]database.RecommendationDismissal{}}
	list, Err := listDismissals(ctx)
	for _, dismissal := range list {
		if dismissal.SetID == "" {
			d.items[dismissal.ItemKey] = true
			continue
		}
		if d.sets[dismissal.ItemKey] == nil {
			d.sets[dismissal.ItemKey] = map[string]database.RecommendationDismissal{}
		}
		d.sets[dismissal.ItemKey][dismissal.SetID] = dismissal
	}
	return d, Err
}

// of is how the set is dismissed, empty when it isn't. A set dismissed until updated shows again once MediUX updates it.
func (d dismissals) of(set database.RecommendedSet) string {
	if d.items[set.ItemKey] {
		return DismissItem
	}
	dismissal, ok := d.sets[set.ItemKey][set.SetID]
	switch {
	case !ok:
		return ""
	case dismissal.UntilUpdated == nil:
		return DismissSet
	case set.SetUpdatedAt.After(*dismissal.UntilUpdated):
		return ""
	default:
		return DismissUntilUpdated
	}
}

// DismissRecommendedSet hides a recommended set the way given. Dismissing until updated keeps when the set was last updated.
func DismissRecommendedSet(ctx context.Context, item database.ItemKey, setID, how string) logging.LogErrorInfo {
	dismissal := database.RecommendationDismissal{ItemKey: item, SetID: setID}
	switch how {
	case DismissSet:
	case DismissItem:
		dismissal.SetID = ""
	case DismissUntilUpdated:
		kept, Err := listRecommendedSets(ctx)
		if Err.Message != "" {
			return Err
		}
		// A set with no update time shows again at its next update
		until := time.Now()
		for _, set := range kept {
			if set.ItemKey == item && set.SetID == setID && !set.SetUpdatedAt.IsZero() {
				until = set.SetUpdatedAt
			}
		}
		dismissal.UntilUpdated = &until
	default:
		return logging.LogErrorInfo{Message: "Unknown way to dismiss a recommended set", Help: "Use set, until_updated or item", Detail: map[string]any{"how": how}}
	}
	if dismissal.SetID == "" && how != DismissItem {
		return logging.LogErrorInfo{Message: "No set to dismiss", Help: "Send the set's ID", Detail: map[string]any{"how": how}}
	}
	return dismissRecommended(ctx, dismissal)
}

// RestoreRecommendedSet removes the requested dismissal. Resuming recommendations for an item keeps individual set dismissals.
func RestoreRecommendedSet(ctx context.Context, item database.ItemKey, setID, how string) logging.LogErrorInfo {
	if how == DismissItem {
		setID = ""
	}
	return restoreRecommended(ctx, item, setID)
}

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

	dismissed, Err := loadDismissals(ctx)
	if Err.Message != "" {
		logAction.SetErrorFromInfo(Err)
		return result, Err
	}
	var watched map[database.ItemKey]bool
	if query.Watched {
		items, Err := listWatchedItems(ctx)
		if Err.Message != "" {
			logAction.SetErrorFromInfo(Err)
			return result, Err
		}
		watched = map[database.ItemKey]bool{}
		for _, item := range items {
			watched[database.ItemKey{TMDB_ID: item.TMDB_ID, LibraryTitle: item.LibraryTitle, Edition: item.Edition}] = true
		}
	}

	// Creators hidden since the last check are left out too
	hidden := hiddenCreators(ctx)

	creator := strings.ToLower(strings.TrimSpace(query.Creator))
	for _, set := range kept {
		if hidden[strings.ToLower(set.Creator)] {
			continue
		}
		how := dismissed.of(set)
		if (how != "") != query.Dismissed || (query.Watched && !watched[set.ItemKey]) {
			continue
		}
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
		if !found || !matchesSearch(query.Search, set.SetTitle, item.Title) {
			continue
		}
		missing := mediaserver.MissingTypes(*item, itemSets)
		fills := slices.DeleteFunc(slices.Clone(set.Fills), func(imageType string) bool { return !missing.Has(imageType) })
		if len(fills) == 0 || (query.ImageType != "" && !slices.Contains(fills, query.ImageType)) {
			continue
		}
		// An image of the missing type, the filtered one or the first
		image, shown := set.Image, fills[0]
		if query.ImageType != "" {
			shown = query.ImageType
		}
		if fillImage, ok := set.FillImages[shown]; ok {
			image = &fillImage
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
			Image:        image,
			Dismissed:    how,
		})
	}

	collator := collate.New(language.English)
	sort.SliceStable(result.Sets, func(i, j int) bool {
		a, b := result.Sets[i], result.Sets[j]
		if query.Sort == SortByTitle {
			if order := collator.CompareString(a.Item.Title, b.Item.Title); order != 0 {
				return order < 0
			}
			// Items with the same title stay apart: by year, then library
			if a.Item.Year != b.Item.Year {
				return a.Item.Year < b.Item.Year
			}
			if a.Item.LibraryTitle != b.Item.LibraryTitle {
				return a.Item.LibraryTitle < b.Item.LibraryTitle
			}
			if a.Item.TMDB_ID != b.Item.TMDB_ID {
				return a.Item.TMDB_ID < b.Item.TMDB_ID
			}
			if a.Item.Edition != b.Item.Edition {
				return a.Item.Edition < b.Item.Edition
			}
		}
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
