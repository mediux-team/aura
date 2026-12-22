package silo

import (
	"aura/config"
	"aura/logging"
	"aura/mediaserver/artwork"
	"aura/models"
	"aura/utils"
	"aura/utils/httpx"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image/png"
	"io"
	"mime/multipart"
	"net/textproto"

	"golang.org/x/text/cases"
	"golang.org/x/text/language"
)

// Silo limits the image file on the item upload endpoint, not the multipart
// envelope. URL imports and collection artwork use different endpoints.
const maxItemUploadBytes = 10 << 20

// Keep the original dimensions and alpha. Only recompress the copy sent to
// Silo, leaving the shared PNG alone for local saves and other servers.
func fitItemPNG(data []byte, limit int) ([]byte, error) {
	if len(data) <= limit {
		return data, nil
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	encoder := png.Encoder{CompressionLevel: png.BestCompression}
	if err := encoder.Encode(&buf, img); err != nil {
		return nil, err
	}
	if buf.Len() > limit {
		return nil, fmt.Errorf("PNG exceeds Silo's upload limit after lossless compression (%d bytes, maximum %d)", buf.Len(), limit)
	}
	return buf.Bytes(), nil
}

func applyImageToMediaItem(ctx context.Context, msConfig config.Config_MediaServer, item *models.MediaItem, itemRatingKey string, remote artwork.Remote, imageType string) (Err logging.LogErrorInfo) {
	ctx, logAction := logging.AddSubActionToContext(ctx, fmt.Sprintf(
		"Silo: Applying '%s' Image to %s",
		cases.Title(language.English).String(imageType), utils.MediaItemInText(*item),
	), logging.LevelDebug)
	defer logAction.Complete()

	Err = logging.LogErrorInfo{}

	// Season images use the poster and backdrop types on the season, and titlecards use the still type on the episode
	siloImageType := map[string]string{
		"poster":          "poster",
		"backdrop":        "backdrop",
		"season_poster":   "poster",
		"season_backdrop": "backdrop",
		"titlecard":       "still",
		"logo":            "logo",
	}[imageType]
	if siloImageType == "" {
		logAction.SetError("Unsupported image type for Silo", "Supported types are poster, backdrop, logo, season_poster, season_backdrop and titlecard",
			map[string]any{"image_type": imageType})
		return *logAction.Error
	}

	// Construct the URL for the Silo server API request
	operation := "apply"
	if remote.PNG != nil {
		operation = "upload"
	}
	u, err := apiURL(msConfig.URL, "admin", "items", itemRatingKey, "images", operation)
	if err != nil {
		logAction.SetError(logging.Error_BaseUrlParsing(err))
		return *logAction.Error
	}
	if remote.PNG != nil {
		remote.PNG, err = fitItemPNG(remote.PNG, maxItemUploadBytes)
		if err != nil {
			logAction.SetError("Cannot upload PNG to Silo: "+err.Error(), "Silo accepts up to 10 MiB. Choose smaller artwork or use Optimized quality if a JPG is available.", nil)
			return *logAction.Error
		}
		return sendArtworkForm(ctx, msConfig, u.String(), "POST", siloImageType, remote)
	}
	body, _ := json.Marshal(SiloImageApplyRequest{
		Type:        siloImageType,
		OriginalURL: remote.URL,
	})

	// Make the HTTP Request to Silo
	_, respBody, Err := makeRequest(ctx, msConfig, u.String(), "POST", body)
	if Err.Message != "" {
		logAction.SetErrorFromInfo(Err)
		return *logAction.Error
	}

	// Decode the Response
	var siloResp SiloImageApplyResponse
	Err = httpx.DecodeResponseToJSON(ctx, respBody, &siloResp, "Silo Image Apply Response")
	if Err.Message != "" {
		logAction.SetErrorFromInfo(Err)
		return *logAction.Error
	}
	logAction.AppendResult("stored_path", siloResp.StoredPath)

	return logging.LogErrorInfo{}
}

// Item uploads name the slot in the form. Collections name it in the URL.
func sendArtworkForm(ctx context.Context, cfg config.Config_MediaServer, url, method, slot string, remote artwork.Remote) logging.LogErrorInfo {
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	var err error
	if slot != "" {
		err = form.WriteField("type", slot)
	}
	if err == nil && remote.URL != "" {
		err = form.WriteField("source_url", remote.URL)
	} else if err == nil {
		header := textproto.MIMEHeader{}
		header.Set("Content-Disposition", `form-data; name="image"; filename="artwork.png"`)
		header.Set("Content-Type", "image/png")
		var part io.Writer
		part, err = form.CreatePart(header)
		if err == nil {
			_, err = part.Write(remote.PNG)
		}
	}
	if err == nil {
		err = form.Close()
	}
	if err != nil {
		return logging.LogErrorInfo{Message: "Failed to build the Silo image request", Help: err.Error()}
	}
	_, _, Err := makeRequestWithHeaders(ctx, cfg, url, method, body.Bytes(), map[string]string{"Content-Type": form.FormDataContentType()})
	return Err
}
