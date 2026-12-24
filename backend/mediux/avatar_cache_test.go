package mediux

import (
	"aura/logging"
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestGetCachedAvatarImage(t *testing.T) {
	previous := fetchProfileImage
	t.Cleanup(func() {
		fetchProfileImage = previous
		profileImageCacheMu.Lock()
		profileImageCache = map[string]cachedProfileImage{}
		profileImageCacheMu.Unlock()
	})
	var fetches atomic.Int32
	release := make(chan struct{})
	fetchProfileImage = func(ctx context.Context, size, imageID string) ([]byte, string, logging.LogErrorInfo) {
		fetches.Add(1)
		<-release
		return []byte("image-" + size + "-" + imageID), "image/png", logging.LogErrorInfo{}
	}

	// A page asking for the same avatar many times at once sends one request
	var wg sync.WaitGroup
	for range 10 {
		wg.Go(func() {
			if data, imageType, Err := GetCachedAvatarImage(context.Background(), "a"); Err.Message != "" || string(data) != "image-w300-a" || imageType != "image/png" {
				t.Errorf("got %q %q %s", data, imageType, Err.Message)
			}
		})
	}
	time.Sleep(20 * time.Millisecond)
	close(release)
	wg.Wait()
	if n := fetches.Load(); n != 1 {
		t.Errorf("fetched %d times, want 1", n)
	}

	// Later it comes from the cache
	GetCachedAvatarImage(context.Background(), "a")
	if n := fetches.Load(); n != 1 {
		t.Errorf("fetched %d times, want 1", n)
	}

	// A day later it's fetched again
	profileImageCacheMu.Lock()
	cached := profileImageCache["w300/a"]
	cached.fetchedAt = time.Now().Add(-ProfileImageCacheDuration)
	profileImageCache["w300/a"] = cached
	profileImageCacheMu.Unlock()
	GetCachedAvatarImage(context.Background(), "a")
	if n := fetches.Load(); n != 2 {
		t.Errorf("fetched %d times, want 2", n)
	}

	// The large copy of a backdrop is kept apart from the small one
	for large, want := range map[bool]string{false: "image-w300-b", true: "image-w1920-b"} {
		if data, _, _ := GetCachedCreatorBackdropImage(context.Background(), "b", large); string(data) != want {
			t.Errorf("backdrop, large %v = %q, want %q", large, data, want)
		}
	}
}
