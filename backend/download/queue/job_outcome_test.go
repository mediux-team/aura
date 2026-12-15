package downloadqueue

import (
	"aura/config"
	"testing"
)

func TestJobOutcome(t *testing.T) {
	oldConfig := config.Current
	t.Cleanup(func() { config.Current = oldConfig })
	config.Current.UserPreferences.ApplyImages = true

	if got := jobOutcome(12, 1, 1, 2); got != "12 images applied, 1 failed, 2 warnings" {
		t.Errorf("outcome = %q", got)
	}

	// With Apply Images off and saving locally on, the images are only saved
	config.Current.UserPreferences.ApplyImages = false
	config.Current.Images.SaveImagesLocally.Enabled = true
	if got := jobOutcome(3, 0, 0, 0); got != "3 images saved only" {
		t.Errorf("outcome = %q, want saved only", got)
	}
}
