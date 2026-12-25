package plex

import (
	"aura/config"
	"aura/logging"
	"aura/mediaserver/localimage"
	"aura/models"
	"aura/utils"
	"aura/utils/httpx"
	"context"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"
)

// GetImageIDs is the image Plex has selected in the place of each image, by image spot.
// Images that couldn't be read are left out.
func (p *Plex) GetImageIDs(ctx context.Context, item models.MediaItem, images []models.ImageFile) (ids map[string]models.ServerImage, Err logging.LogErrorInfo) {
	ctx, logAction := logging.AddSubActionToContext(ctx, fmt.Sprintf("Plex: Getting the Image IDs of %s", utils.MediaItemInText(item)), logging.LevelDebug)
	defer logAction.Complete()

	next := make(chan models.ImageFile, len(images))
	for _, image := range images {
		next <- image
	}
	close(next)

	ids = map[string]models.ServerImage{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	for range min(config.SimultaneousDownloads(), len(images)) {
		wg.Go(func() {
			for image := range next {
				mu.Lock()
				failed := Err.Message != ""
				mu.Unlock()
				if failed {
					return
				}
				selected, found, selectedErr := p.selectedImage(ctx, item, image)
				mu.Lock()
				if selectedErr.Message != "" {
					Err = selectedErr
				} else if found {
					ids[models.ImageSpot(image)] = selected
				}
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	if Err.Message != "" {
		logAction.SetErrorFromInfo(Err)
	}
	logAction.AppendResult("images", len(ids))
	return ids, Err
}

// selectedImage is the image Plex has selected in the place of the image, with its hash
func (p *Plex) selectedImage(ctx context.Context, item models.MediaItem, image models.ImageFile) (selected models.ServerImage, found bool, Err logging.LogErrorInfo) {
	ratingKey := getItemRatingKeyFromImageFile(item, image)
	if ratingKey == "" {
		return selected, false, logging.LogErrorInfo{}
	}
	if selected, found, Err = p.GetSelectedImage(ctx, ratingKey, image.Type); Err.Message != "" || !found {
		return selected, false, Err
	}
	selected.PictureHash, Err = p.uploadedHash(ctx, ratingKey, image.Type)
	return selected, Err.Message == "", Err
}

// uploadedHash is the SHA-1 of the image Plex has selected, empty when it wasn't uploaded
func (p *Plex) uploadedHash(ctx context.Context, ratingKey, imageType string) (hash string, Err logging.LogErrorInfo) {
	u, err := url.Parse(p.Config.URL)
	if err != nil {
		return "", logging.LogErrorInfo{Message: "Failed to parse Plex URL", Help: err.Error()}
	}
	u.Path = path.Join(u.Path, "library", "metadata", ratingKey, plexImageKind(imageType, true))
	_, respBody, Err := makeRequest(ctx, p.Config, u.String(), "GET", nil)
	if Err.Message != "" {
		return "", Err
	}
	var respData PlexGetAllImagesWrapper
	if Err = httpx.DecodeResponseToJSON(ctx, respBody, &respData, "Plex Media Item Images Response"); Err.Message != "" {
		return "", Err
	}
	for _, img := range respData.MediaContainer.Metadata {
		if img.Selected {
			return uploadHash(img.RatingKey), logging.LogErrorInfo{}
		}
	}
	return "", logging.LogErrorInfo{}
}

// GetSelectedImage is the image of the type Plex shows for the movie, show, season or episode.
// It only reads the end of the picture, as Plex takes much longer to list an item's images.
func (p *Plex) GetSelectedImage(ctx context.Context, ratingKey, imageType string) (selected models.ServerImage, found bool, Err logging.LogErrorInfo) {
	resp, end, Err := p.shownImage(ctx, ratingKey, imageType, map[string]string{"Range": fmt.Sprintf("bytes=-%d", localimage.PictureEndSize)})
	if statusCode, _ := Err.Detail["status_code"].(int); statusCode == http.StatusNotFound {
		return selected, false, logging.LogErrorInfo{}
	}
	if Err.Message != "" || len(end) == 0 {
		return selected, false, Err
	}
	size := int64(len(end))
	if resp.StatusCode == http.StatusPartialContent {
		// Like bytes 989093-993252/993253
		_, total, _ := strings.Cut(resp.Header.Get("Content-Range"), "/")
		var err error
		if size, err = strconv.ParseInt(total, 10, 64); err != nil {
			return selected, false, logging.LogErrorInfo{Message: "Plex did not give the size of the image"}
		}
	}
	return models.ServerImage{ID: localimage.PictureID(end, size)}, true, logging.LogErrorInfo{}
}

// shownImage is the file of the image Plex shows
func (p *Plex) shownImage(ctx context.Context, ratingKey, imageType string, headers map[string]string) (*http.Response, []byte, logging.LogErrorInfo) {
	u, err := url.Parse(p.Config.URL)
	if err != nil {
		message, help, detail := logging.Error_BaseUrlParsing(err)
		return nil, nil, logging.LogErrorInfo{Message: message, Help: help, Detail: detail}
	}
	kind := plexImageKind(imageType, false)
	if kind == "poster" {
		kind = "thumb"
	}
	// The time at the end keeps Plex from answering with an older image
	u.Path = path.Join(u.Path, "library", "metadata", ratingKey, kind, strconv.FormatInt(time.Now().Unix(), 10))
	return makeRequestWithHeaders(ctx, p.Config, u.String(), "GET", nil, headers)
}

// uploadHash is the SHA-1 in an uploaded image's ID, like upload://posters/<SHA-1>. Other images have none.
func uploadHash(ratingKey string) string {
	if !strings.HasPrefix(ratingKey, "upload://") {
		return ""
	}
	if hash := path.Base(ratingKey); len(hash) == 40 {
		return hash
	}
	return ""
}
