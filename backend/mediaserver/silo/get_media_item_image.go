package silo

import (
	"aura/config"
	"aura/logging"
	"aura/models"
	"aura/utils"
	"aura/utils/httpx"
	"context"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"strings"
)

func (s *Silo) GetMediaItemImage(ctx context.Context, item *models.MediaItem, imageRatingKey string, imageType string) (imageData []byte, Err logging.LogErrorInfo) {
	ctx, logAction := logging.AddSubActionToContext(ctx, fmt.Sprintf(
		"Silo: Fetching Image (%s) for %s",
		imageType,
		utils.MediaItemInText(*item),
	), logging.LevelDebug)
	defer logAction.Complete()

	imageData = []byte{}
	Err = logging.LogErrorInfo{}

	respBody, Err := GetImageFromSilo(ctx, s.Config, imageRatingKey, imageType)
	// Silo may have changed the item's content ID, so try its other IDs
	if Err.Message != "" && isNotFoundError(Err) && imageRatingKey == item.RatingKey {
		for _, candidate := range contentIDCandidates(item) {
			if candidateData, candidateErr := GetImageFromSilo(ctx, s.Config, candidate, imageType); candidateErr.Message == "" {
				logAction.AppendResult("content_id_changed", map[string]any{"old": imageRatingKey, "new": candidate})
				return candidateData, logging.LogErrorInfo{}
			}
		}
	}
	if Err.Message != "" {
		return imageData, Err
	}

	imageData = respBody
	return imageData, logging.LogErrorInfo{}
}

func GetImageFromSilo(ctx context.Context, msConfig config.Config_MediaServer, ratingKey string, imageType string) (imageData []byte, Err logging.LogErrorInfo) {
	var imageSize string
	switch imageType {
	case "poster", "backdrop", "logo", "thumb":
		imageSize = "large"
	default:
		return imageData, logging.LogErrorInfo{
			Message: "Invalid image type requested",
			Help:    "Valid types are 'poster', 'backdrop', 'thumb' and 'logo'",
			Detail:  map[string]any{"requested_type": imageType},
		}
	}

	// Get the Media Item details from Silo
	siloResp, Err := getCatalogItemDetail(ctx, msConfig, ratingKey, imageSize)
	if Err.Message != "" {
		return imageData, Err
	}

	// Episodes return their still image as the poster
	artworkPath := siloResp.PosterURL
	switch imageType {
	case "backdrop":
		artworkPath = siloResp.BackdropURL
	case "logo":
		artworkPath = siloResp.LogoURL
	}
	if artworkPath == "" {
		return imageData, logging.LogErrorInfo{
			Message: "Silo Server does not have this image",
			Help:    "The requested image may not exist",
			Detail:  map[string]any{"rating_key": ratingKey, "image_type": imageType},
		}
	}
	return getArtwork(ctx, msConfig, artworkPath)
}

// getArtwork downloads artwork from the signed path Silo gives, or from the full URL when it's stored on another host
func getArtwork(ctx context.Context, msConfig config.Config_MediaServer, artworkPath string) (imageData []byte, Err logging.LogErrorInfo) {
	// Construct the URL for the Silo artwork request
	artworkURL, err := url.Parse(artworkPath)
	if err != nil {
		return imageData, logging.LogErrorInfo{
			Message: "Failed to parse Silo artwork URL",
			Help:    "Check the response from the server for more details",
			Detail:  map[string]any{"artwork_url": artworkPath, "error": err.Error()},
		}
	}
	u, err := url.Parse(msConfig.URL)
	if err != nil {
		message, help, detail := logging.Error_BaseUrlParsing(err)
		return imageData, logging.LogErrorInfo{Message: message, Help: help, Detail: detail}
	}

	var resp *http.Response
	var respBody []byte
	if artworkURL.Host != "" && !strings.EqualFold(artworkURL.Host, u.Host) {
		// Another host, like S3 or a CDN, must not get the Silo API key
		resp, respBody, Err = getArtworkFromOtherHost(ctx, artworkPath)
	} else {
		u.Path = path.Join(u.Path, artworkURL.Path)
		u.RawQuery = artworkURL.RawQuery
		resp, respBody, Err = makeRequest(ctx, msConfig, u.String(), "GET", nil)
	}
	if Err.Message != "" {
		return imageData, Err
	}

	// Silo answers unknown paths with its web page
	if strings.HasPrefix(strings.ToLower(resp.Header.Get("Content-Type")), "text/html") {
		return imageData, logging.LogErrorInfo{
			Message: "Silo returned a web page instead of an image",
			Help:    "Check the artwork storage settings in Silo and any proxy in front of it",
			Detail:  map[string]any{"artwork_url": httpx.RedactURL(artworkPath)},
		}
	}

	// Check if the response body is empty
	if len(respBody) == 0 {
		return imageData, logging.LogErrorInfo{
			Message: "Silo Server returned an empty image response",
			Help:    "The requested image may not exist",
			Detail:  nil,
		}
	}

	imageData = respBody
	return imageData, logging.LogErrorInfo{}
}

// getArtworkFromOtherHost requests the URL unchanged and without the Silo headers
func getArtworkFromOtherHost(ctx context.Context, artworkURL string) (resp *http.Response, respBody []byte, Err logging.LogErrorInfo) {
	resp, respBody, Err = httpx.MakeHTTPRequest(ctx, artworkURL, "GET", nil, 60, nil, "Silo artwork storage")
	if Err.Message != "" {
		return nil, nil, Err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, nil, logging.LogErrorInfo{
			Message: fmt.Sprintf("Silo artwork storage returned a %d status code", resp.StatusCode),
			Help:    "Check the artwork storage settings in Silo",
			Detail:  map[string]any{"status_code": resp.StatusCode, "artwork_url": httpx.RedactURL(artworkURL)},
		}
	}
	return resp, respBody, logging.LogErrorInfo{}
}
