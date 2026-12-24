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
	profileImages.ids = map[string]profileImageIDs{}
	previous := cache.MediuxCreators
	t.Cleanup(func() {
		cache.MediuxCreators = previous
		profileImages.ids = map[string]profileImageIDs{}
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
	if len(profileImages.ids) != 3 || profileImages.ids["newcreator"].avatar != "a1" {
		t.Errorf("kept profiles = %+v", profileImages.ids)
	}
}

func TestRereadCreatorAvatarID(t *testing.T) {
	bodies := map[string]string{"/users/listed": `{"data":{"username":"Listed","avatar":{"id":"new-avatar","extension":"png"}}}`}
	fakeAPI(t, bodies)
	profileImages.ids = map[string]profileImageIDs{}
	profileRereads.at = map[string]time.Time{}
	previous := cache.MediuxCreators
	t.Cleanup(func() {
		cache.MediuxCreators = previous
		profileImages.ids = map[string]profileImageIDs{}
		profileRereads.at = map[string]time.Time{}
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
	profileRereads.at["listed"] = time.Now().Add(-profileRereadWait)
	resetResponseCache()
	if avatarID, Err := RereadCreatorAvatarID(testContext(), "Listed"); Err.Message != "" || avatarID != "" {
		t.Errorf("reread after the wait = %q, %s", avatarID, Err.Message)
	}
	if creator, _ := cache.MediuxCreators.GetMediuxCreatorByUsername("Listed"); creator.Avatar != "" {
		t.Errorf("listed avatar = %q", creator.Avatar)
	}
}

func TestCreatorBackdropID(t *testing.T) {
	bodies := map[string]string{
		"/users/listed": `{"data":{"username":"Listed","avatar":null,"backdrop":{"id":"old-backdrop","extension":"jpg"}}}`,
		"/users/plain":  `{"data":{"username":"plain","avatar":null,"backdrop":null}}`,
	}
	fakeAPI(t, bodies)
	reset := func() {
		profileImages.ids = map[string]profileImageIDs{}
		profileRereads.at = map[string]time.Time{}
	}
	reset()
	previous := cache.MediuxCreators
	t.Cleanup(func() {
		cache.MediuxCreators = previous
		reset()
	})
	cache.MediuxCreators = cache.Cache_NewMediuxCreatorCache()
	cache.MediuxCreators.StoreMediuxCreators([]models.MediuxCreatorInfo{{Username: "Listed", Avatar: "listed-avatar"}})

	// Listed creators are read from their profile too, the list has no backdrops
	for username, want := range map[string]string{"Listed": "old-backdrop", "plain": "", "gone": ""} {
		backdropID, Err := CreatorBackdropID(testContext(), username)
		if Err.Message != "" || backdropID != want {
			t.Errorf("%s backdrop = %q, %s, want %q", username, backdropID, Err.Message, want)
		}
	}

	// A changed backdrop is found by reading the profile again
	bodies["/users/listed"] = `{"data":{"username":"Listed","avatar":null,"backdrop":{"id":"new-backdrop","extension":"jpg"}}}`
	resetResponseCache()
	if backdropID, Err := RereadCreatorBackdropID(testContext(), "Listed"); Err.Message != "" || backdropID != "new-backdrop" {
		t.Errorf("reread = %q, %s", backdropID, Err.Message)
	}
	if backdropID, _ := CreatorBackdropID(testContext(), "Listed"); backdropID != "new-backdrop" {
		t.Errorf("backdrop after reread = %q", backdropID)
	}
}

func TestProfileImageGone(t *testing.T) {
	for status, want := range map[int]bool{404: true, 410: true, 500: false, 0: false} {
		Err := logging.LogErrorInfo{Message: "MediUX Server returned a non-success status code", Detail: map[string]any{"status_code": status}}
		if status == 0 {
			Err = logging.LogErrorInfo{}
		}
		if got := ProfileImageGone(Err); got != want {
			t.Errorf("status %d = %v", status, got)
		}
	}
}
