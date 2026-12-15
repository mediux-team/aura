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

// The avatar IDs of creators missing from MediUX's list of creators, by lowercase username
var profileAvatars = struct {
	sync.Mutex
	ids map[string]profileAvatar
}{ids: map[string]profileAvatar{}}

type profileAvatar struct {
	id     string
	readAt time.Time
}

// Profiles read at once, so a page of avatars doesn't flood MediUX
var profileReads = make(chan struct{}, 4)

// avatarRereadWait is how long after a creator's profile is read again for their avatar it isn't read again
const avatarRereadWait = 10 * time.Minute

// When each creator's profile was last read again for their avatar, by lowercase username
var avatarRereads = struct {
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

	// MediUX doesn't take old usernames with dots, spaces or accents
	key := strings.ToLower(username)
	if !validCreatorKey(key) {
		return "", logging.LogErrorInfo{}
	}
	profileAvatars.Lock()
	kept, found := profileAvatars.ids[key]
	profileAvatars.Unlock()
	if found && time.Since(kept.readAt) < AvatarCacheDuration {
		return kept.id, logging.LogErrorInfo{}
	}
	return readProfileAvatarID(ctx, key)
}

// RereadCreatorAvatarID reads a creator's profile again for their avatar ID, when MediUX no longer has the one aura kept.
// A creator who changed their avatar gets the new one, at most every 10 minutes per creator.
func RereadCreatorAvatarID(ctx context.Context, username string) (string, logging.LogErrorInfo) {
	username = CurrentUsername(username)
	key := strings.ToLower(username)
	if !validCreatorKey(key) {
		return "", logging.LogErrorInfo{}
	}

	avatarRereads.Lock()
	at, found := avatarRereads.at[key]
	if found && time.Since(at) < avatarRereadWait {
		avatarRereads.Unlock()
		// Read again a little while ago, what it found is kept
		profileAvatars.Lock()
		kept := profileAvatars.ids[key]
		profileAvatars.Unlock()
		return kept.id, logging.LogErrorInfo{}
	}
	avatarRereads.at[key] = time.Now()
	avatarRereads.Unlock()

	avatarID, Err := readProfileAvatarID(ctx, key)
	if Err.Message != "" {
		// Read again next time
		avatarRereads.Lock()
		delete(avatarRereads.at, key)
		avatarRereads.Unlock()
		return "", Err
	}
	// The list of creators has the new one too, until it's refreshed
	cache.MediuxCreators.SetMediuxCreatorAvatar(username, avatarID)
	return avatarID, logging.LogErrorInfo{}
}

// readProfileAvatarID reads a creator's avatar ID from their profile and keeps it, key is their lowercase username
func readProfileAvatarID(ctx context.Context, key string) (string, logging.LogErrorInfo) {
	select {
	case profileReads <- struct{}{}:
		defer func() { <-profileReads }()
	case <-ctx.Done():
		return "", logging.LogErrorInfo{Message: "The request was cancelled while waiting to read the creator"}
	}

	var profile struct {
		Avatar *apiImage `json:"avatar"`
	}
	avatarID := ""
	status, Err := getAPI(ctx, "/users/"+url.PathEscape(key), &profile, nil)
	switch {
	case isMiss(status):
	case Err.Message != "":
		return "", Err
	case profile.Avatar != nil:
		avatarID = profile.Avatar.ID
	}

	profileAvatars.Lock()
	profileAvatars.ids[key] = profileAvatar{id: avatarID, readAt: time.Now()}
	profileAvatars.Unlock()
	return avatarID, logging.LogErrorInfo{}
}
