package mediux

import (
	"aura/cache"
	"aura/logging"
	"aura/models"
	"testing"
	"time"
)

func TestCreatorAvatarID(t *testing.T) {
	fakeAPI(t, map[string]string{
		"/users/newcreator": `{"data":{"username":"NewCreator","avatar":{"id":"a1","extension":"png"}}}`,
		"/users/plain":      `{"data":{"username":"plain","avatar":null}}`,
	})
	profileAvatars.ids = map[string]profileAvatar{}
	previous := cache.MediuxCreators
	t.Cleanup(func() {
		cache.MediuxCreators = previous
		profileAvatars.ids = map[string]profileAvatar{}
	})
	cache.MediuxCreators = cache.Cache_NewMediuxCreatorCache()
	cache.MediuxCreators.StoreMediuxCreators([]models.MediuxCreatorInfo{{Username: "Listed", Avatar: "listed-avatar"}})

	// Listed creators come from the list, the others from their profile
	for username, want := range map[string]string{"Listed": "listed-avatar", "NewCreator": "a1", "plain": "", "gone": ""} {
		avatarID, Err := CreatorAvatarID(testContext(), username)
		if Err.Message != "" || avatarID != want {
			t.Errorf("%s avatar = %q, %s, want %q", username, avatarID, Err.Message, want)
		}
	}
	// Profiles are kept, even for creators MediUX doesn't have
	if len(profileAvatars.ids) != 3 || profileAvatars.ids["newcreator"].id != "a1" {
		t.Errorf("kept profiles = %+v", profileAvatars.ids)
	}
}

func TestRereadCreatorAvatarID(t *testing.T) {
	bodies := map[string]string{"/users/listed": `{"data":{"username":"Listed","avatar":{"id":"new-avatar","extension":"png"}}}`}
	fakeAPI(t, bodies)
	profileAvatars.ids = map[string]profileAvatar{}
	avatarRereads.at = map[string]time.Time{}
	previous := cache.MediuxCreators
	t.Cleanup(func() {
		cache.MediuxCreators = previous
		profileAvatars.ids = map[string]profileAvatar{}
		avatarRereads.at = map[string]time.Time{}
	})
	cache.MediuxCreators = cache.Cache_NewMediuxCreatorCache()
	cache.MediuxCreators.StoreMediuxCreators([]models.MediuxCreatorInfo{{Username: "Listed", Avatar: "old-avatar"}})

	// The profile has the new avatar, and the list of creators gets it too
	if avatarID, Err := RereadCreatorAvatarID(testContext(), "Listed"); Err.Message != "" || avatarID != "new-avatar" {
		t.Fatalf("reread = %q, %s", avatarID, Err.Message)
	}
	if avatarID, _ := CreatorAvatarID(testContext(), "Listed"); avatarID != "new-avatar" {
		t.Errorf("avatar after reread = %q", avatarID)
	}

	// Read again a little while later, the profile isn't asked for again
	delete(bodies, "/users/listed")
	if avatarID, _ := RereadCreatorAvatarID(testContext(), "Listed"); avatarID != "new-avatar" {
		t.Errorf("reread within the wait = %q", avatarID)
	}

	// After the wait it is, and a creator MediUX no longer has has no avatar
	avatarRereads.at["listed"] = time.Now().Add(-avatarRereadWait)
	resetResponseCache()
	if avatarID, Err := RereadCreatorAvatarID(testContext(), "Listed"); Err.Message != "" || avatarID != "" {
		t.Errorf("reread after the wait = %q, %s", avatarID, Err.Message)
	}
	if creator, _ := cache.MediuxCreators.GetMediuxCreatorByUsername("Listed"); creator.Avatar != "" {
		t.Errorf("listed avatar = %q", creator.Avatar)
	}
}

func TestAvatarGone(t *testing.T) {
	for status, want := range map[int]bool{404: true, 410: true, 500: false, 0: false} {
		Err := logging.LogErrorInfo{Message: "MediUX Server returned a non-success status code", Detail: map[string]any{"status_code": status}}
		if status == 0 {
			Err = logging.LogErrorInfo{}
		}
		if got := AvatarGone(Err); got != want {
			t.Errorf("status %d = %v", status, got)
		}
	}
}
