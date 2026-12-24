package mediux

import (
	"aura/logging"
	"context"
	"net/http"
	"sync"
	"time"
)

// ProfileImageCacheDuration is how long a creator's avatar and backdrop are kept, here and in the browser
const ProfileImageCacheDuration = 24 * time.Hour

type cachedProfileImage struct {
	imageData []byte
	imageType string
	fetchedAt time.Time
}

// profileImageFetch is a request to MediUX for a profile image, shared by everyone asking for it at the same time
type profileImageFetch struct {
	done      chan struct{}
	imageData []byte
	imageType string
	Err       logging.LogErrorInfo
}

// Set in tests
var fetchProfileImage = getProfileImage

var (
	profileImageCacheMu  sync.Mutex
	profileImageCache    = map[string]cachedProfileImage{} // Key: size/ID
	profileImageFetching = map[string]*profileImageFetch{}
)

// GetCachedAvatarImage gets the 300 pixel copy of a creator's avatar, aura shows avatars small
func GetCachedAvatarImage(ctx context.Context, avatarID string) (imageData []byte, imageType string, Err logging.LogErrorInfo) {
	return getCachedProfileImage(ctx, "w300", avatarID)
}

// GetCachedCreatorBackdropImage gets a creator's backdrop, the 300 pixel copy unless large
func GetCachedCreatorBackdropImage(ctx context.Context, backdropID string, large bool) (imageData []byte, imageType string, Err logging.LogErrorInfo) {
	size := "w300"
	if large {
		size = "w1920"
	}
	return getCachedProfileImage(ctx, size, backdropID)
}

// getCachedProfileImage gets a profile image from memory, or from MediUX when it isn't there or is a day old.
// A page shows the same creator many times, so only one request goes to MediUX for them.
func getCachedProfileImage(ctx context.Context, size, imageID string) (imageData []byte, imageType string, Err logging.LogErrorInfo) {
	key := size + "/" + imageID
	profileImageCacheMu.Lock()
	if cached, found := profileImageCache[key]; found && time.Since(cached.fetchedAt) < ProfileImageCacheDuration {
		profileImageCacheMu.Unlock()
		return cached.imageData, cached.imageType, logging.LogErrorInfo{}
	}
	if fetch, found := profileImageFetching[key]; found {
		profileImageCacheMu.Unlock()
		select {
		case <-fetch.done:
			return fetch.imageData, fetch.imageType, fetch.Err
		case <-ctx.Done():
			return nil, "", logging.LogErrorInfo{Message: "The request was cancelled while waiting for the image"}
		}
	}
	fetch := &profileImageFetch{done: make(chan struct{})}
	profileImageFetching[key] = fetch
	profileImageCacheMu.Unlock()

	// Not cancelled with this request, since others may be waiting for it
	fetch.imageData, fetch.imageType, fetch.Err = fetchProfileImage(context.WithoutCancel(ctx), size, imageID)

	profileImageCacheMu.Lock()
	delete(profileImageFetching, key)
	// Only images that loaded are kept, so a failed one is tried again next time
	if fetch.Err.Message == "" && len(fetch.imageData) > 0 {
		profileImageCache[key] = cachedProfileImage{imageData: fetch.imageData, imageType: fetch.imageType, fetchedAt: time.Now()}
	}
	// Drop the images that are a day old
	for id, cached := range profileImageCache {
		if time.Since(cached.fetchedAt) >= ProfileImageCacheDuration {
			delete(profileImageCache, id)
		}
	}
	profileImageCacheMu.Unlock()
	close(fetch.done)

	return fetch.imageData, fetch.imageType, fetch.Err
}

// ProfileImageGone is whether MediUX no longer has the avatar or backdrop, as the creator changed or removed it
func ProfileImageGone(Err logging.LogErrorInfo) bool {
	status, _ := Err.Detail["status_code"].(int)
	return status == http.StatusNotFound || status == http.StatusGone
}
