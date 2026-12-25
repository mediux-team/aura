package silo

import (
	"aura/logging"
	"aura/models"
	"aura/utils"
	"aura/utils/httpx"
	"context"
	"fmt"
	"path"
	"strconv"
	"strings"
)

// GetImageIDs is the image Silo has in the place of each image, by image spot. Images that couldn't be read are left out.
// It's the image's thumbhash. Logos and season backdrops have none, so it's the hash in their stored path.
func (s *Silo) GetImageIDs(ctx context.Context, item models.MediaItem, images []models.ImageFile) (ids map[string]models.ServerImage, Err logging.LogErrorInfo) {
	ctx, logAction := logging.AddSubActionToContext(ctx, fmt.Sprintf("Silo: Getting the Image IDs of %s", utils.MediaItemInText(item)), logging.LevelDebug)
	defer logAction.Complete()
	ids = map[string]models.ServerImage{}

	// With the aura plugin, Silo gets the images later on
	if auraPluginActive(ctx, s, item.LibraryTitle) {
		logAction.SetOutcome("Silo gets the images from the aura plugin")
		return ids, logging.LogErrorInfo{}
	}

	reader := &imageIDReader{silo: s, item: item, details: map[string]map[string]string{}}
	for _, image := range images {
		id, Err := reader.read(ctx, image)
		if Err.Message != "" {
			logAction.SetErrorFromInfo(Err)
			return ids, *logAction.Error
		}
		if id != "" {
			ids[models.ImageSpot(image)] = models.ServerImage{ID: id}
		}
	}
	logAction.AppendResult("images", len(ids))
	return ids, logging.LogErrorInfo{}
}

// imageIDReader keeps what was read, as images of the same item or season are in one response
type imageIDReader struct {
	silo    *Silo
	item    models.MediaItem
	details map[string]map[string]string
}

func (r *imageIDReader) read(ctx context.Context, image models.ImageFile) (string, logging.LogErrorInfo) {
	switch image.Type {
	case "poster", "backdrop":
		return r.from("item", image.Type, func() (map[string]string, logging.LogErrorInfo) {
			details, Err := getCatalogItemDetail(ctx, r.silo.Config, r.item.RatingKey, "")
			return map[string]string{"poster": details.PosterThumbhash, "backdrop": details.BackdropThumbhash}, Err
		})
	case "logo", "season_backdrop":
		contentID := getItemRatingKeyFromImageFile(r.item, image)
		if contentID == "" && image.Type == "season_backdrop" && image.SeasonNumber != nil {
			// Items from the library list have no seasons
			var Err logging.LogErrorInfo
			if contentID, Err = r.from("seasons", "id "+strconv.Itoa(*image.SeasonNumber), func() (map[string]string, logging.LogErrorInfo) { return r.seasons(ctx) }); Err.Message != "" {
				return "", Err
			}
		}
		if contentID == "" {
			return "", logging.LogErrorInfo{}
		}
		return r.from("stored "+contentID, image.Type, func() (map[string]string, logging.LogErrorInfo) {
			var resp SiloCurrentImagesResponse
			Err := r.get(ctx, &resp, map[string]string{"limit": "1"}, "admin", "items", contentID, "images")
			return map[string]string{"logo": storedPathHash(resp.Current.LogoURL), "season_backdrop": storedPathHash(resp.Current.BackdropURL)}, Err
		})
	case "season_poster":
		if image.SeasonNumber == nil {
			return "", logging.LogErrorInfo{}
		}
		return r.from("seasons", strconv.Itoa(*image.SeasonNumber), func() (map[string]string, logging.LogErrorInfo) { return r.seasons(ctx) })
	case "titlecard":
		if image.SeasonNumber == nil || image.EpisodeNumber == nil {
			return "", logging.LogErrorInfo{}
		}
		season := strconv.Itoa(*image.SeasonNumber)
		return r.from("episodes "+season, strconv.Itoa(*image.EpisodeNumber), func() (map[string]string, logging.LogErrorInfo) {
			var resp SiloEpisodesResponse
			Err := r.get(ctx, &resp, nil, "catalog", "series", r.item.RatingKey, "seasons", season, "episodes")
			titlecards := map[string]string{}
			for _, episode := range resp.Items {
				// Without an episode image, Silo shows the show's
				if episode.SeasonNumber == *image.SeasonNumber && (episode.StillIsEpisodeStill == nil || *episode.StillIsEpisodeStill) {
					titlecards[strconv.Itoa(episode.EpisodeNumber)] = episode.StillThumbhash
				}
			}
			return titlecards, Err
		})
	}
	return "", logging.LogErrorInfo{}
}

// seasons is each season's poster by its number, and its content ID by "id " and its number
func (r *imageIDReader) seasons(ctx context.Context) (map[string]string, logging.LogErrorInfo) {
	var resp SiloSeasonsResponse
	Err := r.get(ctx, &resp, nil, "catalog", "series", r.item.RatingKey, "seasons")
	seasons := map[string]string{}
	for _, season := range resp.Items {
		number := strconv.Itoa(season.SeasonNumber)
		seasons[number], seasons["id "+number] = season.PosterThumbhash, season.ContentID
	}
	return seasons, Err
}

// from is the value in the response, which is only requested once
func (r *imageIDReader) from(response, value string, load func() (map[string]string, logging.LogErrorInfo)) (string, logging.LogErrorInfo) {
	values, ok := r.details[response]
	if !ok {
		var Err logging.LogErrorInfo
		if values, Err = load(); Err.Message != "" {
			return "", Err
		}
		r.details[response] = values
	}
	return values[value], logging.LogErrorInfo{}
}

func (r *imageIDReader) get(ctx context.Context, resp any, params map[string]string, pathParts ...string) logging.LogErrorInfo {
	u, err := apiURL(r.silo.Config.URL, pathParts...)
	if err != nil {
		message, help, detail := logging.Error_BaseUrlParsing(err)
		return logging.LogErrorInfo{Message: message, Help: help, Detail: detail}
	}
	query := u.Query()
	for name, value := range params {
		query.Set(name, value)
	}
	u.RawQuery = query.Encode()
	_, respBody, Err := makeRequest(ctx, r.silo.Config, u.String(), "GET", nil)
	if Err.Message != "" {
		return Err
	}
	return httpx.DecodeResponseToJSON(ctx, respBody, resp, "Silo Item Images Response")
}

// storedPathHash is the hash in a stored image's file name, like original.<hash>.webp. It's the same for a copy next to your media.
func storedPathHash(storedPath string) string {
	parts := strings.Split(path.Base(storedPath), ".")
	if len(parts) == 3 && parts[0] == "original" {
		return parts[1]
	}
	return storedPath
}
