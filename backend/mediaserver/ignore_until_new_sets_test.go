package mediaserver

import (
	"aura/logging"
	"aura/models"
	"context"
	"testing"
)

func TestIgnoreUntilNewSets(t *testing.T) {
	previousSets, previousStandalone, previousIgnore := getItemSets, getIgnoredStandalone, reIgnoreItem
	t.Cleanup(func() {
		getItemSets, getIgnoredStandalone, reIgnoreItem = previousSets, previousStandalone, previousIgnore
	})

	for _, tc := range []struct {
		name         string
		sets, assets []string
		setsErr      string
		assetsErr    string
		mode, saved  string
	}{
		{name: "sets and standalone images", sets: []string{"1", "2"}, assets: []string{"a"}, mode: "until-new-set-available", saved: "1,2,standalone:,standalone:a"},
		{name: "only standalone images", assets: []string{"a"}, mode: "until-new-set-available", saved: "standalone:,standalone:a"},
		{name: "nothing yet", mode: "until-set-available", saved: "standalone:"},
		{name: "sets can't be loaded", setsErr: "MediUX is down"},
		{name: "standalone images can't be loaded", sets: []string{"1"}, assetsErr: "MediUX is down"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			getItemSets = func(context.Context, models.MediaItem) (sets []models.SetRef, Err logging.LogErrorInfo) {
				for _, id := range tc.sets {
					sets = append(sets, models.SetRef{PosterSet: models.PosterSet{BaseSetInfo: models.BaseSetInfo{ID: id}}})
				}
				return sets, logging.LogErrorInfo{Message: tc.setsErr}
			}
			getIgnoredStandalone = func(context.Context, string, string, map[int]bool) (assets []models.StandaloneAsset, Err logging.LogErrorInfo) {
				for _, id := range tc.assets {
					assets = append(assets, models.StandaloneAsset{ImageFile: models.ImageFile{ID: id}})
				}
				return assets, logging.LogErrorInfo{Message: tc.assetsErr}
			}
			var gotMode, gotSaved string
			reIgnoreItem = func(_ context.Context, _, _, _, mode, saved string) logging.LogErrorInfo {
				gotMode, gotSaved = mode, saved
				return logging.LogErrorInfo{}
			}
			mode, Err := IgnoreUntilNewSets(context.Background(), models.MediaItem{TMDB_ID: "1", Type: "movie", LibraryTitle: "Movies"})
			if failed := tc.setsErr+tc.assetsErr != ""; (Err.Message != "") != failed {
				t.Errorf("error = %q", Err.Message)
			}
			if mode != tc.mode || gotMode != tc.mode || gotSaved != tc.saved {
				t.Errorf("mode = %q, ignored %q with %q, want %q with %q", mode, gotMode, gotSaved, tc.mode, tc.saved)
			}
		})
	}
}
