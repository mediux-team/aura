package models

import "testing"

func TestImageSpot(t *testing.T) {
	one, two := 1, 2
	spots := map[string]ImageFile{
		"poster|-|-":          {ID: "a", Type: "poster"},
		"season_poster|0|-":   {ID: "b", Type: "season_poster", SeasonNumber: new(int)},
		"season_poster|2|-":   {ID: "c", Type: "season_poster", SeasonNumber: &two},
		"titlecard|1|2":       {ID: "d", Type: "titlecard", SeasonNumber: &one, EpisodeNumber: &two},
		"season_backdrop|2|-": {ID: "e", Type: "season_backdrop", SeasonNumber: &two},
	}
	for want, image := range spots {
		if got := ImageSpot(image); got != want {
			t.Errorf("ImageSpot(%s) = %q, want %q", image.ID, got, want)
		}
	}

	// Each spot keeps one saved asset
	saved := AssetSpots([]SavedAsset{{StandaloneAsset: StandaloneAsset{ImageFile: spots["season_poster|2|-"]}}})
	if _, ok := saved["season_poster|2|-"]; !ok || len(saved) != 1 {
		t.Errorf("spots = %v, want season 2's poster", saved)
	}
}
