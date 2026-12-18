package mediaserver

import (
	"aura/cache"
	"aura/config"
	"aura/database"
	"aura/logging"
	"aura/mediux"
	"aura/models"
	"aura/utils"
	"context"
	"math"
	"slices"
)

// For tests
var (
	getItemSets        = itemSets
	getHiddenCreators  = hiddenCreators
	getItemFromLibrary = func(key database.ItemKey) (*models.MediaItem, bool) {
		return cache.LibraryStore.GetMediaItemFromSectionByTMDBIDAndEdition(key.LibraryTitle, key.TMDB_ID, key.Edition)
	}
)

// hiddenCreators are the creators you hide on MediUX
func hiddenCreators(ctx context.Context) map[string]bool {
	hidden := map[string]bool{}
	if creators, Err := mediux.GetFollowedAndHiddenCreators(ctx); Err.Message == "" {
		for _, creator := range creators {
			if creator.Hide {
				hidden[creator.Username] = true
			}
		}
	}
	return hidden
}

// MissingTypes are the image types the item's saved sets still wait on, with the Download Defaults no saved set selects,
// for the main media server
func MissingTypes(item models.MediaItem, saved []models.DBSavedSet) models.SelectedTypes {
	defaults := models.SelectedTypesFrom(config.Current.UserPreferences.DownloadDefaultsFor(item.LibraryTitle))
	return models.MissingTypesFor(item.Type, saved, defaults, config.Current.MediaServer.Type)
}

// RecommendedSetsFor are the sets that have images of the missing types, without saved sets and hidden creators' sets
func RecommendedSetsFor(item models.MediaItem, sets []models.SetRef, saved []models.DBSavedSet, missing models.SelectedTypes, hidden map[string]bool) []database.RecommendedSet {
	recommended := []database.RecommendedSet{}
	if !missing.Any() {
		return recommended
	}
	for _, set := range sets {
		if hidden[set.Creator] || slices.ContainsFunc(saved, func(s models.DBSavedSet) bool { return s.ID == set.ID }) {
			continue
		}
		fills := models.TypesWithImages(item, set.Images).And(missing)
		if !fills.Any() {
			continue
		}
		recommendedSet := database.RecommendedSet{
			SetID:        set.ID,
			SetType:      set.Type,
			SetTitle:     set.Title,
			Creator:      set.Creator,
			Fills:        fills.Names(),
			SetUpdatedAt: set.DateUpdated,
		}
		if images := itemImages(item, set.Images); len(images) > 0 {
			cover := getMainImage(images)
			recommendedSet.Image = &cover
		}
		recommendedSet.FillImages = fillImages(item, set.Images, fills)
		recommended = append(recommended, recommendedSet)
	}
	return recommended
}

// fillImages is an image of each type the set fills, the first season's or episode's for season images and titlecards
func fillImages(item models.MediaItem, images []models.ImageFile, fills models.SelectedTypes) map[string]models.ImageFile {
	picked := map[string]models.ImageFile{}
	for _, image := range images {
		if !fills.Has(image.Type) || !models.ImageIsForItem(item, image) {
			continue
		}
		if kept, ok := picked[image.Type]; ok && !comesBefore(image, kept) {
			continue
		}
		picked[image.Type] = image
	}
	return picked
}

// comesBefore is whether a is an earlier season or episode than b. Specials come after the other seasons.
func comesBefore(a, b models.ImageFile) bool {
	order := func(image models.ImageFile) (season, episode int) {
		if image.SeasonNumber != nil {
			season = *image.SeasonNumber
		}
		if season == 0 {
			season = math.MaxInt
		}
		if image.EpisodeNumber != nil {
			episode = *image.EpisodeNumber
		}
		return season, episode
	}
	aSeason, aEpisode := order(a)
	bSeason, bEpisode := order(b)
	if aSeason != bSeason {
		return aSeason < bSeason
	}
	return aEpisode < bEpisode
}

// itemImages are the set's images for the item, a collection set has other movies' images too
func itemImages(item models.MediaItem, images []models.ImageFile) []models.ImageFile {
	return slices.DeleteFunc(slices.Clone(images), func(image models.ImageFile) bool {
		return image.ItemTMDB_ID != "" && image.ItemTMDB_ID != item.TMDB_ID
	})
}

// CheckAllRecommendedSets finds the sets for each saved item that have images of types the item is missing
func CheckAllRecommendedSets(ctx context.Context) logging.LogErrorInfo {
	ctx, logAction := logging.AddSubActionToContext(ctx, "Checking Items for Sets with Missing Image Types", logging.LevelInfo)
	defer logAction.Complete()

	// Items whose sets haven't changed on MediUX use their kept copies
	mediux.RefreshTitleIndex(ctx)
	ctx = mediux.ReuseUnchanged(ctx)

	checked, found, Err := checkRecommendedSets(ctx, nil)
	if Err.Message != "" {
		logAction.SetErrorFromInfo(Err)
		return Err
	}
	logAction.SetOutcomef("%d items with missing image types checked, %d sets recommended", checked, found)
	return logging.LogErrorInfo{}
}

// CheckRecommendedSetsForItems finds the recommended sets again for the saved items with these TMDB IDs
func CheckRecommendedSetsForItems(ctx context.Context, tmdbIDs map[string]bool) (checked int, Err logging.LogErrorInfo) {
	if len(tmdbIDs) == 0 {
		return 0, logging.LogErrorInfo{}
	}
	ctx, logAction := logging.AddSubActionToContext(ctx, "Checking Changed Sets' Items for Sets with Missing Image Types", logging.LevelDebug)
	defer logAction.Complete()
	checked, found, Err := checkRecommendedSets(ctx, tmdbIDs)
	if Err.Message != "" {
		logAction.SetErrorFromInfo(Err)
		return checked, Err
	}
	logAction.SetOutcomef("%d items with missing image types checked, %d sets recommended", checked, found)
	return checked, logging.LogErrorInfo{}
}

// checkRecommendedSets checks every saved item, or only those with these TMDB IDs.
// Items with no missing types have their recommended sets removed.
func checkRecommendedSets(ctx context.Context, tmdbIDs map[string]bool) (checked, found int, Err logging.LogErrorInfo) {
	savedSets, Err := database.AllSavedSets(ctx)
	if Err.Message != "" {
		return 0, 0, Err
	}
	recommended, Err := database.ListRecommendedSets(ctx)
	if Err.Message != "" {
		return 0, 0, Err
	}
	wanted := func(key database.ItemKey) bool { return tmdbIDs == nil || tmdbIDs[key.TMDB_ID] }

	// The item's missing types, nothing for an item no longer on the media server
	missingOf := func(key database.ItemKey) (models.SelectedTypes, *models.MediaItem) {
		item, ok := getItemFromLibrary(key)
		if !ok {
			return models.SelectedTypes{}, nil
		}
		return MissingTypes(*item, savedSets[key]), item
	}

	// Items that had recommended sets and no longer have missing types
	cleared := map[database.ItemKey]bool{}
	for _, set := range recommended {
		if !wanted(set.ItemKey) || cleared[set.ItemKey] {
			continue
		}
		if missing, _ := missingOf(set.ItemKey); !missing.Any() {
			cleared[set.ItemKey] = true
			if Err := database.ReplaceRecommendedSets(ctx, set.ItemKey, nil); Err.Message != "" {
				return checked, found, Err
			}
		}
	}

	var hidden map[string]bool
	for key, saved := range savedSets {
		if !wanted(key) {
			continue
		}
		missing, item := missingOf(key)
		if !missing.Any() {
			continue
		}
		if hidden == nil {
			hidden = getHiddenCreators(ctx)
		}
		checked++
		found += checkRecommendedSetsForItem(ctx, key, *item, saved, missing, hidden)
	}
	return checked, found, logging.LogErrorInfo{}
}

// checkRecommendedSetsForItem keeps the item's recommended sets. It's written as an item run.
func checkRecommendedSetsForItem(ctx context.Context, key database.ItemKey, item models.MediaItem, saved []models.DBSavedSet, missing models.SelectedTypes, hidden map[string]bool) (found int) {
	ctx, ld := logging.ItemRun(ctx, utils.MediaItemInfo(item))
	defer ld.Log()
	// Debug until the item has recommended sets
	step := ld.AddAction(ld.Message, logging.LevelDebug)
	ctx = logging.WithCurrentAction(ctx, step)
	defer step.Complete()

	sets, Err := getItemSets(ctx, item)
	if Err.Message != "" {
		step.AppendWarning("sets", "Couldn't get the item's sets: "+Err.Message)
		return 0
	}
	recommended := RecommendedSetsFor(item, sets, saved, missing, hidden)
	if Err := database.ReplaceRecommendedSets(ctx, key, recommended); Err.Message != "" {
		step.SetErrorFromInfo(Err)
		return 0
	}
	if len(recommended) == 0 {
		step.SetOutcomef("no sets with %s, %d sets", utils.JoinNames(typeNames(missing.Names())), len(sets))
		return 0
	}
	step.Level = logging.LevelInfo
	step.SetOutcomef("%d sets with %s", len(recommended), utils.JoinNames(typeNames(missing.Names())))
	return len(recommended)
}

// typeNames are the image types' names, like Square Art
func typeNames(imageTypes []string) []string {
	names := make([]string, 0, len(imageTypes))
	for _, imageType := range imageTypes {
		names = append(names, models.ImageTypeName(imageType))
	}
	return names
}
