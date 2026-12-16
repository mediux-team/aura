package notification

import (
	"context"
	"slices"
	"sync"
	"testing"
	"time"
)

func TestSendInBackground(t *testing.T) {
	release := make(chan struct{})
	var mu sync.Mutex
	sent := []int{}
	var wg sync.WaitGroup
	wg.Add(3)

	// The first message waits, like Discord's rate limit
	SendInBackground(context.Background(), func(ctx context.Context) {
		defer wg.Done()
		<-release
		mu.Lock()
		sent = append(sent, 1)
		mu.Unlock()
	})

	// Queuing more doesn't wait for it
	queued := make(chan struct{})
	go func() {
		for _, n := range []int{2, 3} {
			SendInBackground(context.Background(), func(ctx context.Context) {
				defer wg.Done()
				mu.Lock()
				sent = append(sent, n)
				mu.Unlock()
			})
		}
		close(queued)
	}()
	select {
	case <-queued:
	case <-time.After(time.Second):
		t.Fatal("queuing waited for the message before it")
	}

	// A cancelled caller doesn't stop its message
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	wg.Add(1)
	SendInBackground(ctx, func(ctx context.Context) {
		defer wg.Done()
		mu.Lock()
		if ctx.Err() == nil {
			sent = append(sent, 4)
		}
		mu.Unlock()
	})

	close(release)
	wg.Wait()
	if !slices.Equal(sent, []int{1, 2, 3, 4}) {
		t.Errorf("sent = %v", sent)
	}
}
