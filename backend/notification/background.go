package notification

import (
	"aura/logging"
	"context"
	"sync"
)

// Messages sent in the background go out one at a time, in the order they were queued
var (
	backgroundMu      sync.Mutex
	backgroundQueue   []func()
	backgroundRunning bool
)

// SendInBackground queues send after the messages queued before it, so the caller doesn't wait for rate limits
func SendInBackground(ctx context.Context, send func(context.Context)) {
	ctx = context.WithoutCancel(ctx)
	backgroundMu.Lock()
	defer backgroundMu.Unlock()
	backgroundQueue = append(backgroundQueue, func() { send(ctx) })
	if !backgroundRunning {
		backgroundRunning = true
		go sendBackgroundQueue()
	}
}

// sendBackgroundQueue sends the queued messages until there are none left
func sendBackgroundQueue() {
	for {
		backgroundMu.Lock()
		if len(backgroundQueue) == 0 {
			backgroundRunning = false
			backgroundMu.Unlock()
			return
		}
		send := backgroundQueue[0]
		backgroundQueue[0] = nil
		backgroundQueue = backgroundQueue[1:]
		backgroundMu.Unlock()

		func() {
			defer logging.RecoverPanic("Background Notification")
			send()
		}()
	}
}
