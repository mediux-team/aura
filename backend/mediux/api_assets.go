package mediux

import (
	"aura/logging"
	"aura/models"
	"context"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// How many seasons' assets are read at once for one show
const seasonAssetReadsAtOnce = 4

// apiAsset is an image in a title's or season's assets, in a set or standalone
type apiAsset struct {
	apiImage
	Set *struct {
		Kind string `json:"kind"`
		ID   int    `json:"id"`
	} `json:"set"`
	Creator   apiCreator `json:"creator"`
	CreatedAt time.Time  `json:"createdAt"`
}

// apiTitleAssets is every asset of a show, movie or collection, by slot, newest first
type apiTitleAssets struct {
	Posters    []apiAsset `json:"posters"`
	Backdrops  []apiAsset `json:"backdrops"`
	Logos      []apiAsset `json:"logos"`
	SquareArts []apiAsset `json:"squareArts"`
	Thumbs     []apiAsset `json:"thumbs"`
}

// apiSeasonAssets is every asset of a season, by slot, newest first
type apiSeasonAssets struct {
	Posters   []apiAsset `json:"posters"`
	Backdrops []apiAsset `json:"backdrops"`
	Episodes  []struct {
		EpisodeNumber int        `json:"episodeNumber"`
		Titlecards    []apiAsset `json:"titlecards"`
	} `json:"episodes"`
}

// apiShowSeasons is a show's seasons, for their IDs
type apiShowSeasons struct {
	Seasons []struct {
		ID           int `json:"id"`
		SeasonNumber int `json:"seasonNumber"`
		Episodes     []struct {
			EpisodeNumber int    `json:"episodeNumber"`
			Title         string `json:"title"`
		} `json:"episodes"`
	} `json:"seasons"`
}

// apiAssetDetail is one asset by its ID
type apiAssetDetail struct {
	apiAsset
	Slot   string `json:"slot"`
	Entity struct {
		Kind string `json:"kind"`
		ID   int    `json:"id"`
	} `json:"entity"`
}

// standaloneAsset is the asset for aura, nil when it's in a set
func standaloneAsset(ctx context.Context, asset apiAsset, imageType string, tmdbID int) *models.StandaloneAsset {
	if asset.Set != nil {
		return nil
	}
	image := imageFile(ctx, &asset.apiImage, imageType, tmdbID)
	if image == nil {
		return nil
	}
	return &models.StandaloneAsset{ImageFile: *image, Creator: asset.Creator.Username, Created: asset.CreatedAt}
}

// MissingStandaloneAssets is what couldn't be loaded of a show's season images
type MissingStandaloneAssets struct {
	Seasons []int                // The season numbers that failed, empty when the show's seasons couldn't be read
	Err     logging.LogErrorInfo // The first error, empty when nothing is missing
}

// GetStandaloneAssets is every standalone image MediUX has for a movie or show, newest first in each spot.
// A show's season images come from each season, only the seasons in onlySeasons when it isn't nil.
// It fails when any of them can't be loaded.
func GetStandaloneAssets(ctx context.Context, itemType, tmdbID string, onlySeasons map[int]bool) (assets []models.StandaloneAsset, Err logging.LogErrorInfo) {
	assets, found, Err := titleStandaloneAssets(ctx, itemType, tmdbID)
	if Err.Message != "" || !found || itemType != "show" {
		return assets, Err
	}
	seasonAssets, missing := seasonStandaloneAssets(ctx, tmdbID, onlySeasons)
	if missing.Err.Message != "" {
		return nil, missing.Err
	}
	return append(assets, seasonAssets...), logging.LogErrorInfo{}
}

// GetAvailableStandaloneAssets is GetStandaloneAssets, but season images that can't be loaded are left out and listed in missing
func GetAvailableStandaloneAssets(ctx context.Context, itemType, tmdbID string, onlySeasons map[int]bool) (assets []models.StandaloneAsset, missing MissingStandaloneAssets, Err logging.LogErrorInfo) {
	assets, found, Err := titleStandaloneAssets(ctx, itemType, tmdbID)
	if Err.Message != "" || !found || itemType != "show" {
		return assets, missing, Err
	}
	ctx, logAction := logging.AddSubActionToContext(ctx, "Getting the season images", logging.LevelDebug)
	defer logAction.Complete()
	logAction.FailuresAsWarnings()
	seasonAssets, missing := seasonStandaloneAssets(ctx, tmdbID, onlySeasons)
	return append(assets, seasonAssets...), missing, logging.LogErrorInfo{}
}

// titleStandaloneAssets is a movie or show's own standalone images. found is false when MediUX doesn't have the title.
func titleStandaloneAssets(ctx context.Context, itemType, tmdbID string) (assets []models.StandaloneAsset, found bool, Err logging.LogErrorInfo) {
	id, err := strconv.Atoi(tmdbID)
	if err != nil {
		return nil, false, logging.LogErrorInfo{Message: "'" + tmdbID + "' isn't a TMDB ID"}
	}
	family := "movies"
	if itemType == "show" {
		family = "shows"
	}
	assets = []models.StandaloneAsset{}

	var title apiTitleAssets
	status, Err := getAPI(ctx, "/"+family+"/"+tmdbID+"/assets", &title, nil)
	if status == http.StatusNotFound {
		return assets, false, logging.LogErrorInfo{}
	}
	if Err.Message != "" {
		return nil, false, Err
	}
	for _, slot := range []struct {
		assets    []apiAsset
		imageType string
	}{{title.Posters, "poster"}, {title.Backdrops, "backdrop"}, {title.Logos, "logo"}, {title.SquareArts, "square_art"}, {title.Thumbs, "thumb"}} {
		for _, asset := range slot.assets {
			if standalone := standaloneAsset(ctx, asset, slot.imageType, id); standalone != nil {
				assets = append(assets, *standalone)
			}
		}
	}
	return assets, true, logging.LogErrorInfo{}
}

// seasonStandaloneAssets is the standalone images of a show's seasons and episodes, with the seasons that failed
func seasonStandaloneAssets(ctx context.Context, tmdbID string, onlySeasons map[int]bool) (assets []models.StandaloneAsset, missing MissingStandaloneAssets) {
	id, _ := strconv.Atoi(tmdbID)
	var show apiShowSeasons
	if _, Err := getAPI(ctx, "/shows/"+tmdbID, &show, nil); Err.Message != "" {
		return nil, MissingStandaloneAssets{Err: Err}
	}
	seasons := show.Seasons[:0:0]
	for _, season := range show.Seasons {
		if onlySeasons == nil || onlySeasons[season.SeasonNumber] {
			seasons = append(seasons, season)
		}
	}
	bySeason := make([][]models.StandaloneAsset, len(seasons))
	errs := make([]logging.LogErrorInfo, len(seasons))
	forEachLimited(len(seasons), seasonAssetReadsAtOnce, func(i int) {
		season := seasons[i]
		var seasonAssets apiSeasonAssets
		status, Err := getAPI(ctx, "/seasons/"+strconv.Itoa(season.ID)+"/assets", &seasonAssets, nil)
		if status == http.StatusNotFound {
			return
		}
		if Err.Message != "" {
			errs[i] = Err
			return
		}
		seasonNumber := season.SeasonNumber
		for _, slot := range []struct {
			assets    []apiAsset
			imageType string
		}{{seasonAssets.Posters, "season_poster"}, {seasonAssets.Backdrops, "season_backdrop"}} {
			for _, asset := range slot.assets {
				if standalone := standaloneAsset(ctx, asset, slot.imageType, id); standalone != nil {
					standalone.SeasonNumber = &seasonNumber
					bySeason[i] = append(bySeason[i], *standalone)
				}
			}
		}
		episodeTitles := map[int]string{}
		for _, episode := range season.Episodes {
			episodeTitles[episode.EpisodeNumber] = episode.Title
		}
		for _, episode := range seasonAssets.Episodes {
			for _, asset := range episode.Titlecards {
				if standalone := standaloneAsset(ctx, asset, "titlecard", id); standalone != nil {
					episodeNumber := episode.EpisodeNumber
					standalone.SeasonNumber = &seasonNumber
					standalone.EpisodeNumber = &episodeNumber
					standalone.Title = episodeTitles[episodeNumber]
					bySeason[i] = append(bySeason[i], *standalone)
				}
			}
		}
	})
	for i := range seasons {
		if errs[i].Message != "" {
			missing.Seasons = append(missing.Seasons, seasons[i].SeasonNumber)
			if missing.Err.Message == "" {
				missing.Err = errs[i]
			}
			continue
		}
		assets = append(assets, bySeason[i]...)
	}
	return assets, missing
}

// GetAsset is a standalone image's latest details on MediUX. found is false when MediUX no longer has it,
// as a replaced or removed image gets a new ID.
func GetAsset(ctx context.Context, saved models.ImageFile) (asset models.StandaloneAsset, found bool, Err logging.LogErrorInfo) {
	var detail apiAssetDetail
	status, Err := getAPI(ctx, "/assets/"+url.PathEscape(saved.ID), &detail, nil)
	if status == http.StatusNotFound || status == http.StatusGone {
		return asset, false, logging.LogErrorInfo{}
	}
	if Err.Message != "" {
		return asset, false, Err
	}
	tmdbID, _ := strconv.Atoi(saved.ItemTMDB_ID)
	image := imageFile(ctx, &detail.apiImage, saved.Type, tmdbID)
	if image == nil {
		return asset, false, logging.LogErrorInfo{}
	}
	image.SeasonNumber, image.EpisodeNumber, image.Title = saved.SeasonNumber, saved.EpisodeNumber, saved.Title
	return models.StandaloneAsset{ImageFile: *image, Creator: detail.Creator.Username, Created: detail.CreatedAt}, true, logging.LogErrorInfo{}
}
