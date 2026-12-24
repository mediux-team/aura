package mediux

import (
	"aura/cache"
	"aura/logging"
	"context"
	"net/url"
	"strings"
	"sync"
	"time"
)

// The images on creators' profiles, by lowercase username
var profileImages = struct {
	sync.Mutex
	ids map[string]profileImageIDs
}{ids: map[string]profileImageIDs{}}

type profileImageIDs struct {
	avatar   string
	backdrop string
	readAt   time.Time
}

// Profiles read at once, so a page of creators doesn't flood MediUX
var profileReads = make(chan struct{}, 4)

// profileRereadWait is how long after a creator's profile is read again for a new image it isn't read again
const profileRereadWait = 10 * time.Minute

// When each creator's profile was last read again for a new image, by lowercase username
var profileRereads = struct {
	sync.Mutex
	at map[string]time.Time
}{at: map[string]time.Time{}}

// CreatorAvatarID is a creator's avatar ID, empty when they have none or aren't on MediUX.
// Creators missing from MediUX's list of creators are read from their profile, and kept for a day.
func CreatorAvatarID(ctx context.Context, username string) (string, logging.LogErrorInfo) {
	username = CurrentUsername(username)
	if creator, found := cache.MediuxCreators.GetMediuxCreatorByUsername(username); found {
		return creator.Avatar, logging.LogErrorInfo{}
	}

	images, Err := creatorProfileImages(ctx, username)
	return images.avatar, Err
}

// CreatorBackdropID is the ID of the backdrop on a creator's profile, empty when they have none or aren't on MediUX.
// MediUX's list of creators doesn't have it, so it's read from their profile, and kept for a day.
func CreatorBackdropID(ctx context.Context, username string) (string, logging.LogErrorInfo) {
	images, Err := creatorProfileImages(ctx, CurrentUsername(username))
	return images.backdrop, Err
}

// RereadCreatorAvatarID reads a creator's profile again for their avatar ID, when MediUX no longer has the one aura kept.
// A creator who changed their avatar gets the new one, at most every 10 minutes per creator.
func RereadCreatorAvatarID(ctx context.Context, username string) (string, logging.LogErrorInfo) {
	images, Err := rereadProfileImages(ctx, CurrentUsername(username))
	return images.avatar, Err
}

// RereadCreatorBackdropID reads a creator's profile again for their backdrop ID, like RereadCreatorAvatarID
func RereadCreatorBackdropID(ctx context.Context, username string) (string, logging.LogErrorInfo) {
	images, Err := rereadProfileImages(ctx, CurrentUsername(username))
	return images.backdrop, Err
}

// creatorProfileImages is the images on a creator's profile, kept for a day
func creatorProfileImages(ctx context.Context, username string) (profileImageIDs, logging.LogErrorInfo) {
	// MediUX doesn't take old usernames with dots, spaces or accents
	key := strings.ToLower(username)
	if !validCreatorKey(key) {
		return profileImageIDs{}, logging.LogErrorInfo{}
	}
	profileImages.Lock()
	kept, found := profileImages.ids[key]
	profileImages.Unlock()
	if found && time.Since(kept.readAt) < ProfileImageCacheDuration {
		return kept, logging.LogErrorInfo{}
	}
	return readProfileImages(ctx, key)
}

// rereadProfileImages reads a creator's profile again. Within the wait it's what the last read found.
func rereadProfileImages(ctx context.Context, username string) (profileImageIDs, logging.LogErrorInfo) {
	key := strings.ToLower(username)
	if !validCreatorKey(key) {
		return profileImageIDs{}, logging.LogErrorInfo{}
	}

	profileRereads.Lock()
	at, found := profileRereads.at[key]
	if found && time.Since(at) < profileRereadWait {
		profileRereads.Unlock()
		// Read again a little while ago, what it found is kept
		profileImages.Lock()
		kept := profileImages.ids[key]
		profileImages.Unlock()
		return kept, logging.LogErrorInfo{}
	}
	profileRereads.at[key] = time.Now()
	profileRereads.Unlock()

	images, Err := readProfileImages(ctx, key)
	if Err.Message != "" {
		// Read again next time
		profileRereads.Lock()
		delete(profileRereads.at, key)
		profileRereads.Unlock()
		return profileImageIDs{}, Err
	}
	// The list of creators has the new avatar too, until it's refreshed
	cache.MediuxCreators.SetMediuxCreatorAvatar(username, images.avatar)
	return images, logging.LogErrorInfo{}
}

// readProfileImages reads the images on a creator's profile and keeps them, key is their lowercase username
func readProfileImages(ctx context.Context, key string) (profileImageIDs, logging.LogErrorInfo) {
	select {
	case profileReads <- struct{}{}:
		defer func() { <-profileReads }()
	case <-ctx.Done():
		return profileImageIDs{}, logging.LogErrorInfo{Message: "The request was cancelled while waiting to read the creator"}
	}

	var profile struct {
		Avatar   *apiImage `json:"avatar"`
		Backdrop *apiImage `json:"backdrop"`
	}
	images := profileImageIDs{}
	status, Err := getAPI(ctx, "/users/"+url.PathEscape(key), &profile, nil)
	if Err.Message != "" && !isMiss(status) {
		return profileImageIDs{}, Err
	}
	if !isMiss(status) {
		if profile.Avatar != nil {
			images.avatar = profile.Avatar.ID
		}
		if profile.Backdrop != nil {
			images.backdrop = profile.Backdrop.ID
		}
	}

	images.readAt = time.Now()
	profileImages.Lock()
	profileImages.ids[key] = images
	profileImages.Unlock()
	return images, logging.LogErrorInfo{}
}
