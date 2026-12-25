package ej

import (
	"aura/logging"
	"aura/models"
	"aura/utils/httpx"
	"context"
	"fmt"
	"net/url"
	"path"
	"strconv"
	"strings"
)

// imageListPageSize is how many items are asked for at once, a large library has too many episodes for one response
const imageListPageSize = 1000

// ListLibraryImages calls each for every movie or show in the library, and its seasons and episodes when asked for
func (e *EJ) ListLibraryImages(ctx context.Context, section models.LibrarySection, seasons, episodes bool, each func(models.ListedImages)) logging.LogErrorInfo {
	types := []string{"Movie"}
	if section.Type == "show" {
		types = []string{"Series"}
		if seasons {
			types = append(types, "Season")
		}
		if episodes {
			types = append(types, "Episode")
		}
	}
	u, err := url.Parse(e.Config.URL)
	if err != nil {
		message, help, detail := logging.Error_BaseUrlParsing(err)
		return logging.LogErrorInfo{Message: message, Help: help, Detail: detail}
	}
	u.Path = path.Join(u.Path, "Items")
	query := u.Query()
	query.Set("ParentId", section.ID)
	query.Set("Recursive", "true")
	query.Set("IncludeItemTypes", strings.Join(types, ","))
	query.Set("EnableUserData", "false")
	query.Set("Limit", strconv.Itoa(imageListPageSize))

	for start := 0; ; {
		query.Set("StartIndex", strconv.Itoa(start))
		u.RawQuery = query.Encode()
		_, respBody, Err := makeRequest(ctx, e.Config, u.String(), "GET", nil)
		if Err.Message != "" {
			return Err
		}
		var page imageTagsResponse
		if Err = httpx.DecodeResponseToJSON(ctx, respBody, &page, fmt.Sprintf("%s Library Images Response", e.Config.Type)); Err.Message != "" {
			return Err
		}
		for _, item := range page.Items {
			if listed, ok := listedImages(item); ok {
				each(listed)
			}
		}
		start += len(page.Items)
		if len(page.Items) == 0 || start >= page.TotalRecordCount {
			return logging.LogErrorInfo{}
		}
	}
}

func listedImages(item itemImageTags) (listed models.ListedImages, ok bool) {
	listed = models.ListedImages{TitleKey: item.ID, SeasonNumber: -1, EpisodeNumber: -1, RatingKey: item.ID, IDs: map[string]string{}}
	switch item.Type {
	case "Season":
		if item.IndexNumber == nil {
			return listed, false
		}
		listed.TitleKey, listed.SeasonNumber = item.SeriesID, *item.IndexNumber
	case "Episode":
		if item.IndexNumber == nil || item.ParentIndexNumber == nil {
			return listed, false
		}
		listed.TitleKey, listed.SeasonNumber, listed.EpisodeNumber = item.SeriesID, *item.ParentIndexNumber, *item.IndexNumber
	}
	for _, imageType := range []string{"poster", "backdrop", "logo", "thumb"} {
		listed.IDs[imageType] = item.tag(imageType)
	}
	return listed, true
}

// GetImageFile is the file of the image the item shows, as it is stored
func (e *EJ) GetImageFile(ctx context.Context, ratingKey, imageType, _ string) ([]byte, logging.LogErrorInfo) {
	switch imageType {
	case "season_poster", "titlecard":
		imageType = "poster"
	case "season_backdrop":
		imageType = "backdrop"
	}
	return GetImageFromEJ(ctx, e.Config, ratingKey, imageType)
}
