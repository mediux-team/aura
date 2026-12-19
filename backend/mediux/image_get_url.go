package mediux

import (
	"aura/config"
	"aura/logging"
	"aura/models"
	"context"
	"fmt"
	"net/url"
	"strings"
	"sync"
)

// resolvedQuality selects the same source for cache lookups and URL imports.
func resolvedQuality(image models.ImageFile, quality ImageQuality) ImageQuality {
	if quality == ImageQualityOriginal && config.Current.Mediux.DownloadQuality == "optimized" {
		quality = ImageQualityOptimized
	}
	if quality == ImageQualityOptimized {
		loadedConfig.Lock()
		disabled := loadedConfig.jpgDisabled
		loadedConfig.Unlock()
		if disabled || isLogo(image.Type) || strings.EqualFold(strings.TrimPrefix(image.Extension, "."), "svg") {
			return ImageQualityOriginal
		}
	}
	return quality
}

func UsesJPG(image models.ImageFile) bool {
	return resolvedQuality(image, ImageQualityOriginal) == ImageQualityOptimized
}

// ImageURL selects a MediUX URL using the configured download quality.
func ImageURL(ctx context.Context, image models.ImageFile, imageQuality ImageQuality) (imageURL string, Err logging.LogErrorInfo) {
	ctx, logAction := logging.AddSubActionToContext(ctx, fmt.Sprintf("MediUX: Constructing Image URL for Asset ID '%s'", image.ID), logging.LevelTrace)
	defer logAction.Complete()

	if image.ID == "" {
		logAction.SetError("Asset ID is required to construct MediUX URL", "Please provide a valid Asset ID.", nil)
		return "", *logAction.Error
	}
	if imageQuality != ImageQualityOriginal && imageQuality != ImageQualityThumb && imageQuality != ImageQualityOptimized {
		logAction.SetError("Invalid quality parameter", "Quality must be either 'original', 'thumb', or 'optimized'.",
			map[string]any{"imageQuality": imageQuality})
		return "", *logAction.Error
	}

	imageQuality = resolvedQuality(image, imageQuality)
	templates := imageTemplatesFor()
	switch imageQuality {
	case ImageQualityThumb:
		imageURL = fillImageTemplate(templates.Size, "assets", "w300", image.ID, "")
	case ImageQualityOptimized:
		imageURL = fillImageTemplate(templates.JPG, "assets", "", image.ID, "")
	case ImageQualityOriginal:
		extension, Err := assetExtension(ctx, image)
		if Err.Message != "" {
			logAction.SetErrorFromInfo(Err)
			return "", *logAction.Error
		}
		imageURL = fillImageTemplate(templates.Original, "assets", "", image.ID, extension)
	}

	logAction.AppendResult("url", imageURL)
	logAction.AppendResult("imageQuality", imageQuality)
	return imageURL, logging.LogErrorInfo{}
}

// ImageExtension is an image's file extension, like png
func ImageExtension(ctx context.Context, image models.ImageFile) (string, logging.LogErrorInfo) {
	extension, Err := assetExtension(ctx, image)
	return strings.ToLower(strings.TrimPrefix(extension, ".")), Err
}

// FullQualityImageURL is the image's own file on MediUX, whatever the Download Quality
func FullQualityImageURL(ctx context.Context, image models.ImageFile) (string, logging.LogErrorInfo) {
	extension, Err := ImageExtension(ctx, image)
	if Err.Message != "" {
		return "", Err
	}
	return originalImageURL(image.ID, extension), logging.LogErrorInfo{}
}

// JPGImageURL is MediUX's JPG copy of the image
func JPGImageURL(image models.ImageFile) string {
	return fillImageTemplate(imageTemplatesFor().JPG, "assets", "", image.ID, "")
}

// NotificationImageURL is an image's JPG, which every notification provider can show. A logo has no JPG, so it's the logo's own file.
func NotificationImageURL(ctx context.Context, image models.ImageFile) string {
	if image.ID == "" {
		return ""
	}
	if isLogo(image.Type) {
		imageURL, _ := FullQualityImageURL(ctx, image)
		return imageURL
	}
	return fillImageTemplate(imageTemplatesFor().JPG, "assets", "", image.ID, "")
}

// isLogo is whether the image type is a logo, which has no JPG copy on MediUX
func isLogo(imageType string) bool {
	return imageType == "logo" || imageType == "collection_logo"
}

// originalImageURL is the full quality image on MediUX, whatever the Download Quality. Empty without the file type.
func originalImageURL(id, extension string) string {
	if id == "" || extension == "" {
		return ""
	}
	return fillImageTemplate(imageTemplatesFor().Original, "assets", "", id, strings.TrimPrefix(extension, "."))
}

func fillImageTemplate(template, area, size, id, extension string) string {
	return strings.NewReplacer("{area}", area, "{size}", size, "{id}", id, "{extension}", extension).Replace(template)
}

// Each asset's file extension, so an asset is only looked up once
var assetExtensions = struct {
	sync.Mutex
	byID map[string]string
}{byID: map[string]string{}}

// assetExtension is an image's file extension, from MediUX when it wasn't saved with the image
func assetExtension(ctx context.Context, image models.ImageFile) (string, logging.LogErrorInfo) {
	if image.Extension != "" {
		return image.Extension, logging.LogErrorInfo{}
	}

	assetExtensions.Lock()
	extension, found := assetExtensions.byID[image.ID]
	assetExtensions.Unlock()
	if found {
		return extension, logging.LogErrorInfo{}
	}

	var asset struct {
		Extension string `json:"extension"`
	}
	if _, Err := getAPI(ctx, "/assets/"+url.PathEscape(image.ID), &asset, nil); Err.Message != "" {
		return "", Err
	}
	if asset.Extension == "" {
		return "", logging.LogErrorInfo{Message: "MediUX didn't say the image's file type", Detail: map[string]any{"asset_id": image.ID}}
	}

	assetExtensions.Lock()
	assetExtensions.byID[image.ID] = asset.Extension
	assetExtensions.Unlock()
	return asset.Extension, logging.LogErrorInfo{}
}
