package ej

import (
	"aura/logging"
	"aura/models"
	"aura/utils"
	"aura/utils/httpx"
	"context"
	"fmt"
	"net/url"
	"path"
	"slices"
	"strings"
)

// maxImageTagItems is how many items, seasons or episodes are asked for at once
const maxImageTagItems = 100

type imageTagsResponse struct {
	Items            []itemImageTags `json:"Items"`
	TotalRecordCount int             `json:"TotalRecordCount"`
}

type itemImageTags struct {
	ID                string            `json:"Id"`
	Type              string            `json:"Type"`
	SeriesID          string            `json:"SeriesId"`
	IndexNumber       *int              `json:"IndexNumber"`
	ParentIndexNumber *int              `json:"ParentIndexNumber"`
	ImageTags         map[string]string `json:"ImageTags"`
	BackdropImageTags []string          `json:"BackdropImageTags"`
}

// tag is the tag of the image the item shows for the image type, empty when it has none
func (i itemImageTags) tag(imageType string) string {
	switch imageType {
	case "backdrop", "season_backdrop":
		// The first backdrop is the one shown
		if len(i.BackdropImageTags) > 0 {
			return i.BackdropImageTags[0]
		}
		return ""
	case "logo":
		return i.ImageTags["Logo"]
	case "thumb":
		return i.ImageTags["Thumb"]
	}
	return i.ImageTags["Primary"]
}

// GetImageIDs is the image tag Emby or Jellyfin has in the place of each image, by image spot.
// Images that couldn't be read are left out.
func (e *EJ) GetImageIDs(ctx context.Context, item models.MediaItem, images []models.ImageFile) (ids map[string]models.ServerImage, Err logging.LogErrorInfo) {
	ctx, logAction := logging.AddSubActionToContext(ctx, fmt.Sprintf("%s: Getting the Image IDs of %s", e.Config.Type, utils.MediaItemInText(item)), logging.LevelDebug)
	defer logAction.Complete()
	ids = map[string]models.ServerImage{}

	byRatingKey := map[string][]models.ImageFile{}
	ratingKeys := []string{}
	for _, image := range images {
		ratingKey := getItemRatingKeyFromImageFile(item, image)
		if ratingKey == "" {
			continue
		}
		if _, ok := byRatingKey[ratingKey]; !ok {
			ratingKeys = append(ratingKeys, ratingKey)
		}
		byRatingKey[ratingKey] = append(byRatingKey[ratingKey], image)
	}

	for chunk := range slices.Chunk(ratingKeys, maxImageTagItems) {
		u, err := url.Parse(e.Config.URL)
		if err != nil {
			logAction.SetError(logging.Error_BaseUrlParsing(err))
			return ids, *logAction.Error
		}
		u.Path = path.Join(u.Path, "Items")
		query := u.Query()
		query.Set("Ids", strings.Join(chunk, ","))
		u.RawQuery = query.Encode()
		_, respBody, Err := makeRequest(ctx, e.Config, u.String(), "GET", nil)
		if Err.Message != "" {
			logAction.SetErrorFromInfo(Err)
			return ids, *logAction.Error
		}
		var resp imageTagsResponse
		if Err := httpx.DecodeResponseToJSON(ctx, respBody, &resp, fmt.Sprintf("%s Image Tags Response", e.Config.Type)); Err.Message != "" {
			return ids, Err
		}
		for _, found := range resp.Items {
			for _, image := range byRatingKey[found.ID] {
				tag := found.tag(image.Type)
				if tag != "" {
					ids[models.ImageSpot(image)] = models.ServerImage{ID: tag}
				}
			}
		}
	}
	logAction.AppendResult("images", len(ids))
	return ids, logging.LogErrorInfo{}
}
