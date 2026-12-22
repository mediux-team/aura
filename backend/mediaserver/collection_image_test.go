package mediaserver

import (
	"aura/config"
	"aura/logging"
	"aura/models"
	"context"
	"testing"
)

// A collection image type the server has no place for fails, without asking the server
func TestCollectionImageNotOnServer(t *testing.T) {
	previous := config.Current
	t.Cleanup(func() { config.Current = previous })

	for _, tt := range [][2]string{{"Silo", "logo"}, {"Tofa", "square_art"}, {"Jellyfin", "square_art"}} {
		config.Current.MediaServer = config.Config_MediaServer{Type: tt[0]}
		ctx, ld := logging.CreateLoggingContext(context.Background(), "test")
		action := ld.AddAction("test", logging.LevelInfo)
		_, Err := GetCollectionItemImage(logging.WithCurrentAction(ctx, action), &models.CollectionItem{Title: "300 Collection"}, tt[1])
		action.Complete()
		if Err.Message == "" || action.Status != logging.StatusError {
			t.Errorf("%s on %s should fail: %q, %s", tt[1], tt[0], Err.Message, action.Status)
		}
	}
}
