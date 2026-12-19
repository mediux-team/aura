package tofa

import (
	"aura/config"
	"aura/logging"
	"aura/mediaserver/localimage"
	"aura/mediux"
	"aura/models"
	"aura/utils"
	"aura/utils/httpx"
	"bytes"
	"context"
	"fmt"
	"mime/multipart"
	"net/textproto"
	"net/url"
	"strconv"
)

func (t *Tofa) DownloadApplyImageToMediaItem(ctx context.Context, item *models.MediaItem, imageFile models.ImageFile) (Err logging.LogErrorInfo) {
	ctx, logAction := logging.AddSubActionToContext(ctx, fmt.Sprintf(
		"Tofa: Downloading and Applying %s Image for %s", utils.GetFileDownloadName(item.Title, imageFile), utils.MediaItemInfo(*item)),
		logging.LevelDebug)
	defer logAction.Complete()

	saveLocally := config.Current.Images.SaveImagesLocally.Enabled && t.Config.IsMain()
	takesImage := models.MediaServerTakesImage(t.Config.Type, imageFile.Type)
	if !saveLocally && !takesImage {
		logAction.SetOutcome(utils.NotTakenOutcome(t.Config.Type, imageFile, false))
		return logging.LogErrorInfo{}
	}

	// Get the Image from MediUX, Tofa takes the image itself
	imageData, contentType, Err := mediux.GetImage(ctx, imageFile, mediux.ImageQualityOriginal, utils.ImageLabel(item.Title, item.Year, item.LibraryTitle, imageFile))
	if Err.Message != "" {
		logAction.SetErrorFromInfo(Err)
		return *logAction.Error
	}

	// If SaveImageLocally is enabled, save the image next to the content as well
	// Only the main media server saves images locally
	if saveLocally {
		Err = localimage.SaveImageLocally(ctx, item, imageFile, imageData, contentType, t.GetMediaItemDetails)
		if Err.Message != "" {
			return Err
		}
	}

	// Tofa has no square art or season backdrops, so they're only saved
	if !takesImage {
		logAction.SetOutcome(utils.NotTakenOutcome(t.Config.Type, imageFile, saveLocally))
		return logging.LogErrorInfo{}
	}

	Err = uploadImage(ctx, t.Config, *item, imageFile, imageData, contentType)
	if Err.Message == "" || !isNotFoundError(Err) {
		return Err
	}

	// Tofa may have given the item a new ID, so get the latest details and try again
	logAction.AppendWarning("message", "Media item not found on Tofa server, getting the latest details and trying again")
	found, Err := t.GetMediaItemDetails(ctx, item)
	if Err.Message != "" || !found {
		logAction.SetErrorFromInfo(Err)
		return *logAction.Error
	}
	return uploadImage(ctx, t.Config, *item, imageFile, imageData, contentType)
}

// uploadImage sends the image to the movie or show, replacing aura's earlier uploads of that image
func uploadImage(ctx context.Context, msConfig config.Config_MediaServer, item models.MediaItem, imageFile models.ImageFile, imageData []byte, contentType string) logging.LogErrorInfo {
	ctx, logAction := logging.AddSubActionToContext(ctx, fmt.Sprintf(
		"Tofa: Uploading %s Image to %s", utils.GetFileDownloadName("", imageFile), utils.MediaItemInfo(item),
	), logging.LevelDebug)
	defer logAction.Complete()

	query, Err := uploadQuery(item, imageFile)
	if Err.Message != "" {
		logAction.SetErrorFromInfo(Err)
		return *logAction.Error
	}

	u, err := apiURL(msConfig.URL, "media", item.RatingKey, "artwork", "upload")
	if err != nil {
		logAction.SetError(logging.Error_BaseUrlParsing(err))
		return *logAction.Error
	}
	u.RawQuery = query.Encode()

	body, formType, err := imageForm(imageFile, imageData, contentType)
	if err != nil {
		logAction.SetError("Failed to build the image request", "", map[string]any{"error": err.Error()})
		return *logAction.Error
	}
	_, respBody, Err := makeRequestWithHeaders(ctx, msConfig, u.String(), "POST", body, map[string]string{"Content-Type": formType})
	if Err.Message != "" {
		logAction.SetErrorFromInfo(Err)
		return *logAction.Error
	}

	var uploadResp TofaArtworkUploadResponse
	if Err := httpx.DecodeResponseToJSON(ctx, respBody, &uploadResp, "Tofa Artwork Upload Response"); Err.Message == "" {
		logAction.AppendResult("path", uploadResp.Path)
		logAction.AppendResult("replaced", uploadResp.Replaced)
	}
	return logging.LogErrorInfo{}
}

// uploadQuery is where the image goes: the title, a season by its number, or an episode by its ID
func uploadQuery(item models.MediaItem, imageFile models.ImageFile) (url.Values, logging.LogErrorInfo) {
	query := url.Values{"replace": {"true"}}
	switch imageFile.Type {
	case "poster", "backdrop", "logo":
		query.Set("type", imageFile.Type)
		return query, logging.LogErrorInfo{}
	case "season_poster":
		if imageFile.SeasonNumber != nil {
			query.Set("type", "poster")
			query.Set("season_number", strconv.Itoa(*imageFile.SeasonNumber))
			return query, logging.LogErrorInfo{}
		}
	case "titlecard":
		if episodeID := episodeIDForImage(item, imageFile); episodeID != "" {
			query.Set("type", "still")
			query.Set("episode_id", episodeID)
			return query, logging.LogErrorInfo{}
		}
		return query, logging.LogErrorInfo{
			Message: "The episode for this titlecard isn't on the Tofa server",
			Help:    "Ensure the episode is in the Tofa library",
			Detail:  map[string]any{"season": imageFile.SeasonNumber, "episode": imageFile.EpisodeNumber},
		}
	}
	return query, logging.LogErrorInfo{
		Message: "Unsupported image type for Tofa",
		Help:    "Tofa takes posters, backdrops, logos, season posters and titlecards",
		Detail:  map[string]any{"image_type": imageFile.Type},
	}
}

func episodeIDForImage(item models.MediaItem, imageFile models.ImageFile) string {
	if imageFile.SeasonNumber == nil || imageFile.EpisodeNumber == nil || item.Series == nil {
		return ""
	}
	for _, season := range item.Series.Seasons {
		if season.SeasonNumber != *imageFile.SeasonNumber {
			continue
		}
		for _, episode := range season.Episodes {
			if episode.EpisodeNumber == *imageFile.EpisodeNumber {
				return episode.RatingKey
			}
		}
	}
	return ""
}

// imageForm is the image as multipart form data in the file field
func imageForm(imageFile models.ImageFile, imageData []byte, contentType string) ([]byte, string, error) {
	if contentType == "" {
		contentType = "image/jpeg"
	}
	extension := map[string]string{"image/png": ".png", "image/webp": ".webp"}[contentType]
	if extension == "" {
		extension = ".jpg"
	}
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	header := textproto.MIMEHeader{}
	header.Set("Content-Disposition", fmt.Sprintf(`form-data; name="file"; filename="%s%s"`, imageFile.ID, extension))
	header.Set("Content-Type", contentType)
	part, err := form.CreatePart(header)
	if err != nil {
		return nil, "", err
	}
	if _, err := part.Write(imageData); err != nil {
		return nil, "", err
	}
	if err := form.Close(); err != nil {
		return nil, "", err
	}
	return body.Bytes(), form.FormDataContentType(), nil
}
