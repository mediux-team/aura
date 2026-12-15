package siloplugin

import (
	"aura/cache"
	"aura/database"
	autodownload "aura/download/auto"
	"aura/logging"
	"aura/mediaserver"
	"aura/mediux"
	"aura/models"
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"
)

// How often the media server can be asked for new items for an item aura doesn't have
const newItemsCheckInterval = 30 * time.Second

var (
	newItemsCheckMu   sync.Mutex
	lastNewItemsCheck time.Time
)

// checkForNewItems adds the main media server's new items to aura's libraries, at most every 30 seconds.
// Requests at the same time wait for the one check. It reports whether the caller should look again.
func checkForNewItems(ctx context.Context) bool {
	newItemsCheckMu.Lock()
	defer newItemsCheckMu.Unlock()
	if time.Since(lastNewItemsCheck) < newItemsCheckInterval {
		return true
	}
	lastNewItemsCheck = time.Now()
	_, Err := checkNewItems(ctx)
	return Err.Message == ""
}

// Image is one MediUX image for an item, for the Silo plugin
type Image struct {
	ID            string    `json:"id"`
	Kind          string    `json:"kind"` // poster, backdrop, logo, season_poster, season_backdrop or titlecard
	SeasonNumber  *int      `json:"season_number,omitempty"`
	EpisodeNumber *int      `json:"episode_number,omitempty"`
	Language      string    `json:"language"` // Language name from MediUX, empty for textless
	Modified      time.Time `json:"modified"`
	SetID         string    `json:"set_id"`    // Empty for a standalone image
	SetTitle      string    `json:"set_title"` // "Standalone image" for a standalone image
	SetType       string    `json:"set_type"`  // standalone for a standalone image
	Creator       string    `json:"creator"`
	SetRank       int       `json:"set_rank"`         // 1 is the best set for the item
	Saved         bool      `json:"saved"`            // From a saved set, with its type selected
	Width         int       `json:"width,omitempty"`  // Size of the original in pixels, left out when MediUX didn't say
	Height        int       `json:"height,omitempty"` //
	PreviewURL    string    `json:"preview_url"`      // A small thumbnail
	LargeURL      string    `json:"large_url"`        // The full size JPG, for larger previews
	OriginalURL   string    `json:"original_url"`     // Public, Silo can only download artwork from public addresses on a refresh
	DownloadPath  string    `json:"download_path"`    // Signed, the plugin calls it with notify=1 when Silo uses the image
}

// What Silo asks for images for
const (
	PurposeRefresh = "refresh" // Silo picks the images itself, so only saved and favorite creator images are offered
	PurposeGallery = "gallery" // The image picker, every image is offered
)

// Set in tests
var (
	getFavorites      = autodownload.FavoriteOrder
	getMovieSets      = mediux.GetMovieItemSets
	getCollectionSets = mediux.GetMovieItemCollectionSets
	getShowSets       = mediux.GetShowItemSets
	rankSets          = autodownload.RankSets
	rankSetsBy        = autodownload.RankSetsBy
	checkNewItems     = mediaserver.CheckForNewMediaItems
	previewURL        = func(ctx context.Context, image models.ImageFile) (string, logging.LogErrorInfo) {
		return mediux.ImageURL(ctx, image, mediux.ImageQualityThumb)
	}
	largeURL = func(ctx context.Context, image models.ImageFile) (string, logging.LogErrorInfo) {
		return mediux.ImageURL(ctx, image, mediux.ImageQualityOptimized)
	}
	originalURL = func(ctx context.Context, image models.ImageFile) (string, logging.LogErrorInfo) {
		return mediux.ImageURL(ctx, image, mediux.ImageQualityOriginal)
	}
	getStandaloneAssets = mediux.GetStandaloneAssets
	listSavedAssets     = database.ListSavedAssets
)

// The set title and type Silo shows for a standalone image
const (
	standaloneTitle = "Standalone image"
	standaloneType  = "standalone"
)

// NormalizeItemType turns Silo's series into aura's show
func NormalizeItemType(itemType string) string {
	if itemType == "series" {
		return "show"
	}
	return itemType
}

// libraryItems returns aura's items for the TMDB ID and type, in every library
func libraryItems(tmdbID, itemType string) []models.MediaItem {
	items := []models.MediaItem{}
	for _, item := range cache.LibraryStore.GetMediaItemsByTMDBID(tmdbID) {
		if item.Type == itemType {
			items = append(items, item)
		}
	}
	return items
}

// itemSets returns every MediUX set with the item, with only the item's own images
func itemSets(ctx context.Context, item models.MediaItem) ([]models.SetRef, logging.LogErrorInfo) {
	var sets []models.SetRef
	switch item.Type {
	case "show":
		showSets, _, Err := getShowSets(ctx, item.TMDB_ID, item.LibraryTitle, item.Edition)
		if Err.Message != "" {
			return nil, Err
		}
		sets = showSets
	case "movie":
		setItems := map[string]models.IncludedItem{}
		movieSets, Err := getMovieSets(ctx, item.TMDB_ID, item.LibraryTitle, item.Edition, &setItems)
		if Err.Message != "" {
			return nil, Err
		}
		collectionSets, Err := getCollectionSets(ctx, item.TMDB_ID, item.LibraryTitle, item.Edition, &setItems)
		if Err.Message != "" {
			return nil, Err
		}
		sets = append(movieSets, collectionSets...)
	default:
		return nil, logging.LogErrorInfo{Message: fmt.Sprintf("Unknown item type '%s'", item.Type)}
	}

	// Collection sets have every movie's images, keep only this item's. Silo has no square art.
	for i := range sets {
		images := []models.ImageFile{}
		for _, image := range sets[i].Images {
			if (image.ItemTMDB_ID == "" || image.ItemTMDB_ID == item.TMDB_ID) && models.IsKnownImageType(image.Type) && models.MediaServerTakesImage("Silo", image.Type) {
				images = append(images, image)
			}
		}
		sets[i].Images = images
	}
	return sets, logging.LogErrorInfo{}
}

// savedSets combines the saved sets of the item in every library
func savedSets(items []models.MediaItem) []models.DBSavedSet {
	saved := []models.DBSavedSet{}
	seen := map[string]int{}
	for _, item := range items {
		for _, set := range item.DBSavedSets {
			if i, ok := seen[set.ID]; ok {
				saved[i].SelectedTypes = saved[i].SelectedTypes.Or(set.SelectedTypes)
				continue
			}
			seen[set.ID] = len(saved)
			saved = append(saved, set)
		}
	}
	return saved
}

// ItemImages returns the MediUX images for the item, the best ranked set first.
// For a refresh, each type only has the images of one set: a saved or queued set with it, otherwise the best ranked favorite creator's set for a Download Defaults type.
func ItemImages(ctx context.Context, tmdbID, itemType, purpose string) ([]Image, logging.LogErrorInfo) {
	ctx, logAction := logging.AddSubActionToContext(ctx, fmt.Sprintf("Silo Plugin: Getting Images for %s %s (%s)", itemType, tmdbID, purpose), logging.LevelDebug)
	defer logAction.Complete()

	itemType = NormalizeItemType(itemType)
	items := libraryItems(tmdbID, itemType)
	// A new item may not be in aura's libraries yet
	if len(items) == 0 && checkForNewItems(ctx) {
		items = libraryItems(tmdbID, itemType)
	}
	if len(items) == 0 {
		logAction.AppendResult("skipped", "the item isn't in aura's libraries")
		return []Image{}, logging.LogErrorInfo{}
	}

	// Ranked as one item, with the saved sets of every library
	item := items[0]
	item.DBSavedSets = savedSets(items)
	sets, Err := itemSets(ctx, item)
	if Err.Message != "" {
		logAction.SetErrorFromInfo(Err)
		return nil, Err
	}
	sets = rankSets(ctx, item, sets)

	selectedBySet := map[string]models.SelectedTypes{}
	for _, set := range item.DBSavedSets {
		selectedBySet[set.ID] = set.SelectedTypes
	}

	order := getFavorites(ctx)

	// On a refresh each image type comes from one set, so Silo can't use images from two sets
	refresh := purpose != PurposeGallery
	owners := map[string]string{}
	if refresh {
		claimed := map[string]models.SelectedTypes{}
		for id, types := range selectedBySet {
			claimed[id] = types
		}
		queued := queuedTypes(ctx)
		for _, libraryItem := range items {
			for id, types := range queued[itemKey(libraryItem)] {
				claimed[id] = claimed[id].Or(types)
			}
		}
		wanted := models.SelectedTypes{}
		for _, libraryItem := range items {
			wanted = wanted.Or(autodownload.DownloadDefaultTypes(libraryItem.LibraryTitle))
		}
		owners = typeOwners(item, sets, claimed, order, wanted)
	}

	// The spots the item's saved standalone images own, in every library
	savedSpots := savedAssetSpots(ctx, items)

	images := []Image{}
	for rank, set := range sets {
		for _, image := range set.Images {
			selected, saved := selectedBySet[set.ID]
			saved = saved && selected.Has(image.Type)
			if refresh && owners[image.Type] != set.ID {
				continue
			}
			// On a refresh a saved standalone image keeps its spot
			if _, owned := savedSpots[models.ImageSpot(image)]; refresh && owned {
				continue
			}
			pluginImage, Err := siloImage(ctx, item, image, Image{SetID: set.ID, SetTitle: set.Title, SetType: set.Type, Creator: set.Creator, SetRank: rank + 1, Saved: saved}, refresh)
			if Err.Message != "" {
				if Err.Message == errSigning {
					logAction.SetErrorFromInfo(Err)
					return nil, Err
				}
				logAction.AppendWarning(image.ID, Err.Message)
				continue
			}
			images = append(images, pluginImage)
		}
	}

	// Standalone images come after the sets. A refresh only has the saved ones, from aura's database.
	standalone := []models.StandaloneAsset{}
	if refresh {
		for _, saved := range savedSpots {
			standalone = append(standalone, saved.StandaloneAsset)
		}
		slices.SortFunc(standalone, func(a, b models.StandaloneAsset) int {
			return strings.Compare(models.ImageSpot(a.ImageFile), models.ImageSpot(b.ImageFile))
		})
	} else {
		found, Err := getStandaloneAssets(ctx, item.Type, item.TMDB_ID, itemSeasons(items))
		if Err.Message != "" {
			logAction.AppendWarning("standalone_images", Err.Message)
		}
		standalone = found
	}
	for _, asset := range standalone {
		if !models.MediaServerTakesImage("Silo", asset.Type) {
			continue
		}
		asset.ItemTMDB_ID = item.TMDB_ID
		saved := savedSpots[models.ImageSpot(asset.ImageFile)].ID == asset.ID
		pluginImage, Err := siloImage(ctx, item, asset.ImageFile, Image{SetTitle: standaloneTitle, SetType: standaloneType, Creator: asset.Creator, SetRank: len(sets) + 1, Saved: saved}, refresh)
		if Err.Message != "" {
			if Err.Message == errSigning {
				logAction.SetErrorFromInfo(Err)
				return nil, Err
			}
			logAction.AppendWarning(asset.ID, Err.Message)
			continue
		}
		images = append(images, pluginImage)
	}
	rankImagesByType(item, sets, images, order)
	logAction.AppendResult("sets", len(sets))
	logAction.AppendResult("images", len(images))
	return images, logging.LogErrorInfo{}
}

const errSigning = "Failed to sign the download URL"

// siloImage is a MediUX image for the plugin, with its URLs and a signed download path. info has its set.
func siloImage(ctx context.Context, item models.MediaItem, image models.ImageFile, info Image, refresh bool) (Image, logging.LogErrorInfo) {
	preview, Err := previewURL(ctx, image)
	if Err.Message != "" {
		return Image{}, Err
	}
	large, Err := largeURL(ctx, image)
	if Err.Message != "" {
		return Image{}, Err
	}
	original, Err := originalURL(ctx, image)
	if Err.Message != "" {
		return Image{}, Err
	}
	signed, err := SignDownloadToken(ctx, DownloadToken{
		TMDB_ID:       item.TMDB_ID,
		ItemType:      item.Type,
		SetID:         info.SetID,
		ImageID:       image.ID,
		ImageType:     image.Type,
		Modified:      image.Modified,
		SeasonNumber:  image.SeasonNumber,
		EpisodeNumber: image.EpisodeNumber,
		Creator:       info.Creator,
		Refresh:       refresh,
		Standalone:    info.SetType == standaloneType,
	})
	if err != nil {
		return Image{}, logging.LogErrorInfo{Message: errSigning, Help: err.Error()}
	}
	info.ID = image.ID
	info.Kind = image.Type
	info.SeasonNumber = image.SeasonNumber
	info.EpisodeNumber = image.EpisodeNumber
	info.Language = image.Language
	info.Modified = image.Modified
	info.Width = image.Width
	info.Height = image.Height
	info.PreviewURL = preview
	info.LargeURL = large
	info.OriginalURL = original
	info.DownloadPath = "/api/plugin/silo/download/" + signed
	return info, logging.LogErrorInfo{}
}

// savedAssetSpots is the saved standalone images of the item in every library, by spot. Ones MediUX removed are left out.
func savedAssetSpots(ctx context.Context, items []models.MediaItem) map[string]models.SavedAsset {
	spots := map[string]models.SavedAsset{}
	for _, item := range items {
		edition := item.Edition
		saved, Err := listSavedAssets(ctx, database.SavedAssetsFilter{TMDB_ID: item.TMDB_ID, LibraryTitle: item.LibraryTitle, Edition: &edition})
		if Err.Message != "" {
			continue
		}
		for _, asset := range saved {
			spot := models.ImageSpot(asset.ImageFile)
			if _, taken := spots[spot]; asset.Removed || taken {
				continue
			}
			spots[spot] = asset
		}
	}
	return spots
}

// itemSeasons is the seasons the item has in any library, nil when they aren't known
func itemSeasons(items []models.MediaItem) map[int]bool {
	var seasons map[int]bool
	for _, item := range items {
		if item.Series == nil || len(item.Series.Seasons) == 0 {
			continue
		}
		if seasons == nil {
			seasons = map[int]bool{}
		}
		for _, season := range item.Series.Seasons {
			seasons[season.SeasonNumber] = true
		}
	}
	return seasons
}

// rankImagesByType orders the images of a type with its own favorite creator list by that list.
// They keep their places among the other types' images, and SetRank is the set's rank for the type.
func rankImagesByType(item models.MediaItem, sets []models.SetRef, images []Image, order models.FavoriteOrder) {
	for _, kind := range models.FavoriteImageTypes {
		if _, own := order.ByType[kind]; !own {
			continue
		}
		rankOf := map[string]int{}
		for i, set := range rankSetsBy(item, sets, order.For(kind)) {
			rankOf[set.ID] = i + 1
		}
		places := []int{}
		kindImages := []Image{}
		for i, image := range images {
			if image.Kind == kind {
				places = append(places, i)
				kindImages = append(kindImages, image)
			}
		}
		// Standalone images stay after the sets
		rank := func(image Image) int {
			if image.SetType == standaloneType {
				return len(sets) + 1
			}
			return rankOf[image.SetID]
		}
		slices.SortStableFunc(kindImages, func(a, b Image) int { return rank(a) - rank(b) })
		for i, place := range places {
			kindImages[i].SetRank = rank(kindImages[i])
			images[place] = kindImages[i]
		}
	}
}

// typeOwners is the set each image type comes from on a refresh.
// A saved or queued set with the type comes first, otherwise the best ranked favorite creator's set with it, for the wanted types.
// A type with its own favorite creator list is ranked by that list.
// A wanted type no set has goes to the best favorite creator's set, so it's saved if the set adds it later.
func typeOwners(item models.MediaItem, sets []models.SetRef, claimed map[string]models.SelectedTypes, order models.FavoriteOrder, wanted models.SelectedTypes) map[string]string {
	owners := map[string]string{}
	for _, set := range sets {
		types, ok := claimed[set.ID]
		if !ok {
			continue
		}
		for _, image := range set.Images {
			if _, taken := owners[image.Type]; !taken && types.Has(image.Type) {
				owners[image.Type] = set.ID
			}
		}
	}

	for _, kind := range models.FavoriteImageTypes {
		if _, taken := owners[kind]; taken || !wanted.Has(kind) {
			continue
		}
		// The kind's sets from its favorite creators, in its own order when it has one
		ranked := sets
		if _, own := order.ByType[kind]; own {
			ranked = rankSetsBy(item, sets, order.For(kind))
		}
		favorites := order.For(kind)
		ranked = slices.DeleteFunc(slices.Clone(ranked), func(set models.SetRef) bool {
			return !slices.ContainsFunc(favorites, func(name string) bool { return strings.EqualFold(name, set.Creator) })
		})
		if len(ranked) == 0 {
			continue
		}
		owners[kind] = ranked[0].ID
		for _, set := range ranked {
			if slices.ContainsFunc(set.Images, func(image models.ImageFile) bool { return image.Type == kind }) {
				owners[kind] = set.ID
				break
			}
		}
	}
	return owners
}

// queuedTypes is the types of each set waiting in the Download Queue, by item key and set ID
func queuedTypes(ctx context.Context) map[string]map[string]models.SelectedTypes {
	queued := map[string]map[string]models.SelectedTypes{}
	jobs, _ := getQueueJobs(ctx)
	for _, job := range jobs {
		if job.Status != "pending" && job.Status != "processing" {
			continue
		}
		key := job.TMDB_ID + "|" + job.LibraryTitle + "|" + job.Edition
		for _, set := range job.Payload.PosterSets {
			if set.ToDelete {
				continue
			}
			if queued[key] == nil {
				queued[key] = map[string]models.SelectedTypes{}
			}
			queued[key][set.ID] = queued[key][set.ID].Or(set.SelectedTypes)
		}
	}
	return queued
}

func itemKey(item models.MediaItem) string {
	return item.TMDB_ID + "|" + item.LibraryTitle + "|" + item.Edition
}

// ownedTypes is the types a set owns
func ownedTypes(owners map[string]string, setID string) models.SelectedTypes {
	owned := models.SelectedTypes{}
	for kind, owner := range owners {
		if owner != setID {
			continue
		}
		owned = owned.With(kind)
	}
	return owned
}
