package ej

import (
	"aura/config"
	"aura/logging"
	"aura/utils/httpx"
	"context"
	"crypto/sha1"
	"fmt"
	"net/url"
	"path"
	"slices"
	"strconv"
	"strings"
)

// replacedBackdrop is the backdrop shown before a new one is uploaded
type replacedBackdrop struct {
	hash  [sha1.Size]byte
	found bool
}

// getReplacedBackdrop reads the backdrop shown now
func getReplacedBackdrop(ctx context.Context, msConfig config.Config_MediaServer, ratingKey string, currentImages []EmbyJellyItemImagesResponse) (old replacedBackdrop) {
	if !slices.ContainsFunc(currentImages, func(image EmbyJellyItemImagesResponse) bool { return image.ImageType == "Backdrop" }) {
		return old
	}
	data, Err := getBackdropAt(ctx, msConfig, ratingKey, 0)
	if Err.Message != "" {
		logging.Event(ctx, logging.LevelWarn, "Could not read the current backdrop, so it's kept", map[string]any{"error": Err.Message})
		return old
	}
	return replacedBackdrop{hash: sha1.Sum(data), found: true}
}

// remove deletes the replaced backdrop, once the new one is shown. Moving the new one to the front swaps the two files,
// so the old picture is in the file that was uploaded. Another file next to the media is never deleted.
func (old replacedBackdrop) remove(ctx context.Context, msConfig config.Config_MediaServer, ratingKey string, uploaded EmbyJellyItemImagesResponse, newImage []byte) {
	if !old.found || uploaded.ImageIndex == 0 {
		return
	}
	ctx, logAction := logging.AddSubActionToContext(ctx, fmt.Sprintf("%s: Removing the Replaced Backdrop", msConfig.Type), logging.LevelDebug)
	defer logAction.Complete()
	// The new backdrop is applied, so a problem here is a warning
	logAction.FailuresAsWarnings()

	shown, Err := getBackdropAt(ctx, msConfig, ratingKey, 0)
	if Err.Message != "" {
		logAction.AppendWarning("message", "Could not read the new backdrop: "+Err.Message)
		return
	}
	if sha1.Sum(shown) != sha1.Sum(newImage) {
		logAction.SetOutcome("kept, as the new backdrop isn't the one shown")
		return
	}
	images, Err := listImages(ctx, msConfig, ratingKey)
	if Err.Message != "" {
		logAction.AppendWarning("message", "Could not list the backdrops: "+Err.Message)
		return
	}
	// A media server that moves the others back one place has it second
	for _, index := range slices.Compact([]int{uploaded.ImageIndex, 1}) {
		i := slices.IndexFunc(images, func(image EmbyJellyItemImagesResponse) bool {
			return image.ImageType == "Backdrop" && image.ImageIndex == index
		})
		if i < 0 {
			continue
		}
		// The file is the media server's own, or the one just uploaded
		isUploadedFile := uploaded.ImagePath != "" && images[i].ImagePath == uploaded.ImagePath
		if !isUploadedFile && !inServerFolder(images[i].ImagePath) {
			continue
		}
		data, Err := getBackdropAt(ctx, msConfig, ratingKey, index)
		if Err.Message != "" || sha1.Sum(data) != old.hash {
			continue
		}
		u, err := url.Parse(msConfig.URL)
		if err != nil {
			logAction.SetError(logging.Error_BaseUrlParsing(err))
			return
		}
		u.Path = path.Join(u.Path, "Items", ratingKey, "Images", "Backdrop", strconv.Itoa(index))
		if _, _, Err := makeRequest(ctx, msConfig, u.String(), "DELETE", nil); Err.Message != "" {
			logAction.AppendWarning("message", "Could not remove the replaced backdrop: "+Err.Message)
			return
		}
		logAction.SetOutcome("removed")
		return
	}
	logAction.SetOutcome("kept, as it wasn't found")
}

// inServerFolder is whether the image's file is in the media server's own folder, not next to the media
func inServerFolder(imagePath string) bool {
	return strings.Contains(strings.ReplaceAll(imagePath, `\`, "/"), "/metadata/library/")
}

func listImages(ctx context.Context, msConfig config.Config_MediaServer, ratingKey string) (images []EmbyJellyItemImagesResponse, Err logging.LogErrorInfo) {
	u, err := url.Parse(msConfig.URL)
	if err != nil {
		message, help, detail := logging.Error_BaseUrlParsing(err)
		return nil, logging.LogErrorInfo{Message: message, Help: help, Detail: detail}
	}
	u.Path = path.Join(u.Path, "Items", ratingKey, "Images")
	_, respBody, Err := makeRequest(ctx, msConfig, u.String(), "GET", nil)
	if Err.Message != "" {
		return nil, Err
	}
	Err = httpx.DecodeResponseToJSON(ctx, respBody, &images, fmt.Sprintf("%s Images Response", msConfig.Type))
	return images, Err
}

// getBackdropAt is the file of one of the item's backdrops
func getBackdropAt(ctx context.Context, msConfig config.Config_MediaServer, ratingKey string, index int) ([]byte, logging.LogErrorInfo) {
	u, err := url.Parse(msConfig.URL)
	if err != nil {
		message, help, detail := logging.Error_BaseUrlParsing(err)
		return nil, logging.LogErrorInfo{Message: message, Help: help, Detail: detail}
	}
	u.Path = path.Join(u.Path, "Items", ratingKey, "Images", "Backdrop", strconv.Itoa(index))
	_, data, Err := makeRequest(ctx, msConfig, u.String(), "GET", nil)
	return data, Err
}
