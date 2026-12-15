package routes_sonarr_radarr

import (
	"aura/logging"
	"aura/models"
	"context"
	"slices"
	"testing"
)

func testContext() context.Context {
	ctx, ld := logging.CreateLoggingContext(context.Background(), "test")
	return logging.WithCurrentAction(ctx, ld.AddAction("test", logging.LevelInfo))
}

// A new season gets its poster and backdrop, specials too, and each episode its titlecard
func TestSonarrImages(t *testing.T) {
	n := func(v int) *int { return &v }
	images := []models.ImageFile{
		{ID: "poster", Type: "poster"},
		{ID: "s1", Type: "season_poster", SeasonNumber: n(1)},
		{ID: "s2", Type: "season_poster", SeasonNumber: n(2)},
		{ID: "sb2", Type: "season_backdrop", SeasonNumber: n(2)},
		{ID: "s0", Type: "season_poster", SeasonNumber: n(0)},
		{ID: "sb0", Type: "season_backdrop", SeasonNumber: n(0)},
		{ID: "e2-1", Type: "titlecard", SeasonNumber: n(2), EpisodeNumber: n(1)},
		{ID: "e2-2", Type: "titlecard", SeasonNumber: n(2), EpisodeNumber: n(2)},
		{ID: "e1-3", Type: "titlecard", SeasonNumber: n(1), EpisodeNumber: n(3)},
	}
	// The saved show already has season 1
	saved := models.MediaItem{Series: &models.MediaItemSeries{Seasons: []models.MediaItemSeason{{SeasonNumber: 1}}}}
	all := models.DBPosterSetDetail{SelectedTypes: models.SelectedTypes{SeasonPoster: true, SeasonBackdrop: true, Titlecard: true}}
	payload := func(upgrade bool, episodes ...[2]int) SonarrWebHookOnUpgradePayload {
		p := SonarrWebHookOnUpgradePayload{IsUpgrade: upgrade}
		for _, e := range episodes {
			p.Episodes = append(p.Episodes, SonarrEpisode{SeasonNumber: e[0], EpisodeNumber: e[1]})
		}
		return p
	}
	ids := func(images []models.ImageFile) []string {
		out := []string{}
		for _, image := range images {
			out = append(out, image.ID)
		}
		return out
	}

	for _, tc := range []struct {
		name    string
		payload SonarrWebHookOnUpgradePayload
		set     models.DBPosterSetDetail
		want    []string
	}{
		{"two episodes of a new season share its poster and backdrop", payload(false, [2]int{2, 1}, [2]int{2, 2}), all, []string{"s2", "sb2", "e2-1", "e2-2"}},
		{"a season the show has only gets the titlecard", payload(false, [2]int{1, 3}), all, []string{"e1-3"}},
		{"new specials get the specials poster and backdrop", payload(false, [2]int{0, 1}), all, []string{"s0", "sb0"}},
		{"an upgrade only applies the titlecard again", payload(true, [2]int{2, 1}), all, []string{"e2-1"}},
		{"only the selected types", payload(false, [2]int{2, 1}), models.DBPosterSetDetail{SelectedTypes: models.SelectedTypes{SeasonBackdrop: true}}, []string{"sb2"}},
	} {
		if got := ids(sonarrImages(testContext(), tc.payload, saved, tc.set, images)); !slices.Equal(got, tc.want) {
			t.Errorf("%s: images = %v, want %v", tc.name, got, tc.want)
		}
	}
}
