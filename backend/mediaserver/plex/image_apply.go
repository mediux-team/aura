package plex

import (
	"aura/config"
	"aura/logging"
	"aura/mediaserver/artwork"
	"aura/models"
	"aura/utils"
	"context"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"strings"

	"golang.org/x/text/cases"
	"golang.org/x/text/language"
)

// Plex accepts either a URL query parameter or the raw image in the POST body.
func (p *Plex) applyArtwork(ctx context.Context, key string, source *artwork.Image) logging.LogErrorInfo {
	imageType := plexImageKind(source.File.Type, true)
	// Construct the URL for the Plex API request
	base, err := url.Parse(p.Config.URL)
	if err != nil {
		return logging.LogErrorInfo{Message: "Failed to parse Plex URL", Help: err.Error()}
	}
	base.Path = path.Join(base.Path, "library", "metadata", key, imageType)
	return source.Import(ctx, "Plex", func(remote artwork.Remote) logging.LogErrorInfo {
		u := *base // A PNG retry must not inherit the failed JPG's url parameter.
		headers := map[string]string{}
		if remote.URL != "" {
			query := u.Query()
			query.Set("url", remote.URL)
			u.RawQuery = query.Encode()
		} else {
			headers["Content-Type"] = "image/png"
		}
		_, _, Err := makeRequestWithHeaders(ctx, p.Config, u.String(), "POST", remote.PNG, headers)
		return Err
	})
}

func applyImageToMediaItem(ctx context.Context, msConfig config.Config_MediaServer, item *models.MediaItem, itemRatingKey, imageKey, imageType string) (Err logging.LogErrorInfo) {
	ctx, logAction := logging.AddSubActionToContext(ctx, fmt.Sprintf(
		"Plex: Applying '%s' Image to %s",
		cases.Title(language.English).String(imageType), utils.MediaItemInText(*item),
	), logging.LevelDebug)
	defer logAction.Complete()

	Err = logging.LogErrorInfo{}

	// PUT Method is used when saving images locally
	// PUT Method requires the posterType to be singular (poster or art)
	//
	// POST Method is used when not using a local image
	// POST Method requires the posterType to be plural (posters or arts)

	var requestMethod string
	if strings.HasPrefix(imageKey, "metadata://") {
		// Local asset, use PUT method
		requestMethod = "PUT"
		imageType = plexImageKind(imageType, false)
	} else if strings.HasPrefix(imageKey, "http://") || strings.HasPrefix(imageKey, "https://") {
		// Remote asset, use POST method
		requestMethod = "POST"
		imageType = plexImageKind(imageType, true)
	} else {
		logAction.SetError("Invalid image key format", "Image key must start with 'metadata://' or 'http(s)://'", map[string]any{"imageKey": imageKey})
		return *logAction.Error
	}

	// Construct the URL for the Plex API request
	u, err := url.Parse(msConfig.URL)
	if err != nil {
		logAction.SetError("Failed to parse base URL", "Ensure the URL is valid", map[string]any{"error": err.Error()})
		return *logAction.Error
	}
	u.Path = path.Join(u.Path, "library", "metadata", itemRatingKey, imageType)
	query := u.Query()
	query.Set("url", imageKey)
	u.RawQuery = query.Encode()
	URL := u.String()

	// Make the HTTP Request to Plex
	resp, respBody, Err := makeRequest(ctx, msConfig, URL, requestMethod, nil)
	if Err.Message != "" {
		return Err
	}
	defer resp.Body.Close()

	if http.MethodPut == requestMethod {
		if !strings.HasPrefix(string(respBody), "/library/metadata/") {
			logAction.SetError("Plex Server did not return a valid response for PUT image request", "Ensure the image key is correct and accessible", nil)
			return *logAction.Error
		}
	}

	return logging.LogErrorInfo{}
}

// plexImageKind is Plex's name for the image type, plural for a URL and singular for a local asset
func plexImageKind(imageType string, plural bool) string {
	kind := "poster"
	switch imageType {
	case "backdrop", "season_backdrop", "collection_backdrop":
		kind = "art"
	case "logo", "collection_logo":
		kind = "clearLogo"
	case "square_art", "collection_square_art":
		kind = "squareArt"
	}
	if plural {
		return kind + "s"
	}
	return kind
}
