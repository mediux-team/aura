// Package artwork selects the file to save or send to each media server.
package artwork

import (
	"aura/logging"
	"aura/mediux"
	"aura/models"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"strings"
	"sync"
)

// File formats are independent of the slots in models.MediaServerTakesImage.
var supportedImageFormats = map[string]map[string]bool{
	"Plex":     {"jpg": true, "png": true, "webp": true, "gif": true},
	"Emby":     {"jpg": true, "png": true},
	"Jellyfin": {"jpg": true, "png": true, "webp": true, "gif": true, "avif": true, "svg": true},
	"Silo":     {"jpg": true, "png": true, "webp": true},
	"Tofa":     {"jpg": true, "png": true, "webp": true},
}

func SupportsImageFormat(server, format string) bool {
	format, _, _ = strings.Cut(strings.ToLower(format), ";")
	format = strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(format), "."), "image/")
	switch format {
	case "jpeg":
		format = "jpg"
	case "svg+xml":
		format = "svg"
	}
	return supportedImageFormats[server][format]
}

// Image belongs to one download. Its destinations share it, also at the same time,
// so even with the disk cache off we fetch and convert at most once.
type Image struct {
	mu              sync.Mutex // Protects download, png and ConversionError
	File            models.ImageFile
	Label           string
	Fetch           func(context.Context, models.ImageFile, mediux.ImageQuality, string) (mediux.DownloadedImage, logging.LogErrorInfo)
	download        mediux.DownloadedImage
	png             []byte
	ConversionError logging.LogErrorInfo
}

func New(file models.ImageFile) *Image {
	return &Image{File: file, Fetch: mediux.FetchImage}
}

// Bytes returns a single file all the given destinations can read.
func (i *Image) Bytes(ctx context.Context, servers ...string) ([]byte, string, logging.LogErrorInfo) {
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.download.Data == nil {
		download, err := i.Fetch(ctx, i.File, mediux.ImageQualityOriginal, i.Label)
		if err.Message != "" {
			return nil, "", err
		}
		i.download = download
	}
	for _, server := range servers {
		if SupportsImageFormat(server, i.download.ContentType) {
			continue
		}
		if i.png == nil && i.ConversionError.Message == "" {
			data, err := toPNG(ctx, i.download.Data, i.download.ContentType, i.File)
			if err != nil {
				i.ConversionError = logging.LogErrorInfo{Message: fmt.Sprintf("Failed to convert %s to PNG for %s: %v", i.download.ContentType, server, err), Detail: map[string]any{"asset_id": i.File.ID}}
			} else {
				i.png = data
			}
		}
		return i.png, "image/png", i.ConversionError
	}
	return i.download.Data, i.download.ContentType, logging.LogErrorInfo{}
}

// fetched is what Bytes downloaded so far
func (i *Image) fetched() mediux.DownloadedImage {
	i.mu.Lock()
	defer i.mu.Unlock()
	return i.download
}

// UploadedHash is the SHA-1 of the file Bytes gave for the server, empty when it wasn't fetched
func (i *Image) UploadedHash(server string) string {
	i.mu.Lock()
	defer i.mu.Unlock()
	data := i.download.Data
	if data != nil && !SupportsImageFormat(server, i.download.ContentType) {
		data = i.png
	}
	if data == nil {
		return ""
	}
	hash := sha1.Sum(data)
	return hex.EncodeToString(hash[:])
}

// Remote keeps URL imports for compatible sources. Converted images have to
// be uploaded directly since the MediUX URL still points at the original.
type Remote struct {
	URL string
	PNG []byte
}

// Import also handles a missing JPG when the server fetches the URL itself.
// Retry only if MediUX actually returned an original in place of the JPG.
func (i *Image) Import(ctx context.Context, server string, send func(Remote) logging.LogErrorInfo) logging.LogErrorInfo {
	if i.File.ID == "" {
		return logging.LogErrorInfo{Message: "Asset ID is required to apply an image"}
	}
	remote, err := i.remote(ctx, server)
	if err.Message != "" {
		return err
	}
	result := send(remote)
	if result.Message == "" || remote.URL != mediux.JPGImageURL(i.File) {
		return result
	}
	_, _, fetchErr := i.Bytes(ctx)
	if fetchErr.Message != "" || i.fetched().Quality != mediux.ImageQualityOriginal {
		return result
	}
	fallback, err := i.remote(ctx, server)
	if err.Message != "" {
		return err
	}
	return send(fallback)
}

func (i *Image) remote(ctx context.Context, server string) (Remote, logging.LogErrorInfo) {
	download := i.fetched()
	if download.Quality == mediux.ImageQualityOptimized || (download.Data == nil && mediux.UsesJPG(i.File)) {
		return Remote{URL: mediux.JPGImageURL(i.File)}, logging.LogErrorInfo{}
	}
	format := download.ContentType
	if format == "" {
		ext, err := mediux.ImageExtension(ctx, i.File)
		if err.Message != "" {
			return Remote{}, err
		}
		format = ext
	}
	if !SupportsImageFormat(server, format) {
		data, contentType, err := i.Bytes(ctx, server)
		if err.Message != "" {
			return Remote{}, err
		}
		if contentType == "image/png" {
			return Remote{PNG: data}, err
		}
	}
	url, err := mediux.FullQualityImageURL(ctx, i.File)
	return Remote{URL: url}, err
}
