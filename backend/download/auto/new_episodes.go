package autodownload

import (
	"aura/database"
	"aura/logging"
	"aura/models"
	"context"
)

// Set in tests
var addMediaItemEpisodes = database.AddMediaItemEpisodes

// saveNewEpisodes saves a show's new episodes that have no saved image, for the Some Titlecards and Some Season Posters filters.
// An episode with a saved image isn't saved, so it's still new when its set is checked.
func saveNewEpisodes(ctx context.Context, item models.MediaItem, dbItem models.DBSavedItem) {
	// Without new episodes the standalone images aren't needed
	if len(newEpisodesWithoutImages(item, dbItem, nil)) == 0 {
		return
	}
	assets, Err := listSavedAssets(ctx, database.SavedAssetsFilter{TMDB_ID: item.TMDB_ID, LibraryTitle: item.LibraryTitle, Edition: &item.Edition})
	if Err.Message != "" {
		logging.Event(ctx, logging.LevelWarn, "Failed to save the show's new episodes", map[string]any{"error": Err.Message})
		return
	}
	seasons := newEpisodesWithoutImages(item, dbItem, assets)
	if len(seasons) == 0 {
		return
	}
	item.Series = &models.MediaItemSeries{Seasons: seasons}
	if Err := addMediaItemEpisodes(ctx, item); Err.Message != "" {
		logging.Event(ctx, logging.LevelWarn, "Failed to save the show's new episodes", map[string]any{"error": Err.Message})
	}
}

// newEpisodesWithoutImages is the episodes the show wasn't saved with, by season, that no saved set or standalone image
// has a titlecard for. A new season with a saved season image is left out.
func newEpisodesWithoutImages(item models.MediaItem, dbItem models.DBSavedItem, assets []models.SavedAsset) []models.MediaItemSeason {
	if item.Series == nil || dbItem.MediaItem.Series == nil {
		return nil
	}
	savedSeasons := map[int]bool{}
	skipEpisodes := map[EpisodeRef]bool{}
	for _, season := range dbItem.MediaItem.Series.Seasons {
		savedSeasons[season.SeasonNumber] = true
		for _, episode := range season.Episodes {
			skipEpisodes[EpisodeRef{SeasonNumber: season.SeasonNumber, EpisodeNumber: episode.EpisodeNumber}] = true
		}
	}

	seasonImages := map[int]bool{}
	addImage := func(image models.ImageFile) {
		switch {
		case image.SeasonNumber == nil:
		case image.Type == "season_poster" || image.Type == "season_backdrop":
			seasonImages[*image.SeasonNumber] = true
		case image.Type == "titlecard" && image.EpisodeNumber != nil:
			skipEpisodes[EpisodeRef{SeasonNumber: *image.SeasonNumber, EpisodeNumber: *image.EpisodeNumber}] = true
		}
	}
	for _, set := range dbItem.PosterSets {
		for _, image := range set.Images {
			if set.SelectedTypes.Has(image.Type) {
				addImage(image)
			}
		}
	}
	for _, asset := range assets {
		addImage(asset.ImageFile)
	}

	var seasons []models.MediaItemSeason
	for _, season := range item.Series.Seasons {
		if !savedSeasons[season.SeasonNumber] && seasonImages[season.SeasonNumber] {
			continue
		}
		var episodes []models.MediaItemEpisode
		for _, episode := range season.Episodes {
			if !skipEpisodes[EpisodeRef{SeasonNumber: season.SeasonNumber, EpisodeNumber: episode.EpisodeNumber}] {
				episodes = append(episodes, episode)
			}
		}
		if len(episodes) > 0 {
			season.Episodes = episodes
			seasons = append(seasons, season)
		}
	}
	return seasons
}
