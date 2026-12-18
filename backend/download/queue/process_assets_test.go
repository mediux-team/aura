package downloadqueue

import (
	"aura/models"
	"slices"
	"testing"
)

func number(n int) *int { return &n }

// A show with seasons 1 and 2, and a set with both season posters and the show's poster
func assetTestJob(source string) models.DBSavedItem {
	item := models.MediaItem{TMDB_ID: "1", Type: "show", Title: "Show", LibraryTitle: "Shows", RatingKey: "10",
		Series: &models.MediaItemSeries{Seasons: []models.MediaItemSeason{{SeasonNumber: 1}, {SeasonNumber: 2}}}}
	set := models.DBPosterSetDetail{
		PosterSet: models.PosterSet{BaseSetInfo: models.BaseSetInfo{ID: "s", Type: "show", Title: "Set"}, Images: []models.ImageFile{
			{ID: "p", Type: "poster"},
			{ID: "s1", Type: "season_poster", SeasonNumber: number(1)},
			{ID: "s2", Type: "season_poster", SeasonNumber: number(2)},
		}},
		SelectedTypes: models.SelectedTypes{Poster: true, SeasonPoster: true},
	}
	return models.DBSavedItem{MediaItem: item, PosterSets: []models.DBPosterSetDetail{set}, Source: source}
}

// A standalone poster saved for season 2
var savedSeason2 = models.SavedAsset{RowID: 7, AutoDownload: true, StandaloneAsset: models.StandaloneAsset{
	ImageFile: models.ImageFile{ID: "a2", Type: "season_poster", SeasonNumber: number(2)}, Creator: "sharivari"}}

func imageIDs(images []models.ImageFile) []string {
	ids := []string{}
	for _, image := range images {
		ids = append(ids, image.ID)
	}
	return ids
}

func TestBulkRedownloadSharedTypes(t *testing.T) {
	job := assetTestJob(models.SourceBulkRedownload)
	a := &job.PosterSets[0]
	a.Creator = "alpha"
	a.SelectedTypes.Titlecard = true
	a.Images = append(a.Images, models.ImageFile{ID: "card", Type: "titlecard", SeasonNumber: number(1), EpisodeNumber: number(4)})
	b := models.DBPosterSetDetail{
		PosterSet: models.PosterSet{BaseSetInfo: models.BaseSetInfo{ID: "b", Type: "show", Title: "B", Creator: "bravo"},
			Images: []models.ImageFile{
				{ID: "b1", Type: "season_poster", SeasonNumber: number(1)},
				{ID: "b2", Type: "season_poster", SeasonNumber: number(2)},
				{ID: "b-card", Type: "titlecard", SeasonNumber: number(1), EpisodeNumber: number(4)},
			}},
		SelectedTypes: models.SelectedTypes{SeasonPoster: true, Titlecard: true},
	}
	c := b
	c.ID, c.Creator, c.SelectedTypes.Titlecard = "c", "charlie", false
	job.PosterSets = append(job.PosterSets, b, c)
	setA := a.ID
	notes, dropped := resolveRedownloadTypes(&job, func() models.FavoriteOrder {
		return models.FavoriteOrder{Main: []string{"alpha"}, ByType: map[string][]string{"season_poster": {"bravo"}}}
	})
	lost := "Season Posters went to set b by bravo, it got one in the same check"
	if !slices.Equal(notes[setA], []string{lost}) || len(notes["b"]) != 0 ||
		!slices.Equal(notes["c"], []string{lost, "No image types are left for this set, so it wasn't downloaded"}) {
		t.Errorf("notes = %q", notes)
	}
	if len(dropped) != 1 || dropped[0].ID != "c" {
		t.Errorf("dropped = %+v, want set c", dropped)
	}
	if len(job.PosterSets) != 2 || job.PosterSets[0].SelectedTypes != (models.SelectedTypes{Poster: true, Titlecard: true}) ||
		job.PosterSets[1].SelectedTypes != b.SelectedTypes {
		t.Fatalf("expected both sets to keep waiting for titlecards and only bravo to keep season posters, got %+v", job.PosterSets)
	}
	plan := planSetImages(job, nil)
	if !slices.Equal(imageIDs(plan.images[0]), []string{"p"}) || !slices.Equal(imageIDs(plan.images[1]), []string{"b1", "b2"}) {
		t.Errorf("planned images = %v, %v", imageIDs(plan.images[0]), imageIDs(plan.images[1]))
	}
}

// A restricted redownload must never turn into a full set download after a tie.
func TestRedownloadKeepsImageRestrictions(t *testing.T) {
	job := assetTestJob(models.SourceRedownload)
	job.PosterSets[0].OnlyImages = []models.QueuedImage{{ID: "s1", Type: "season_poster"}}
	b := job.PosterSets[0]
	b.ID, b.Creator, b.OnlyImages = "b", "bravo", nil
	b.SelectedTypes = models.SelectedTypes{SeasonPoster: true}
	job.PosterSets = append(job.PosterSets, b)
	_, _ = resolveRedownloadTypes(&job, func() models.FavoriteOrder { return models.FavoriteOrder{Main: []string{"bravo"}} })
	plan := planSetImages(job, nil)
	if len(plan.images[0]) != 0 || !slices.Equal(imageIDs(plan.images[1]), []string{"s1", "s2"}) {
		t.Errorf("planned images = %v, %v", imageIDs(plan.images[0]), imageIDs(plan.images[1]))
	}
}

func TestPlanSetImages(t *testing.T) {
	reapply := func(job models.DBSavedItem, setChange bool) models.DBSavedItem {
		job.PosterSets[0].OnlyImages = []models.QueuedImage{
			{ID: "s1", Type: "season_poster", ReasonTitle: "Season Added"},
			{ID: "s2", Type: "season_poster", ReasonTitle: "Season Added", SetChange: setChange},
		}
		return job
	}
	removed := savedSeason2
	removed.Removed = true
	withOwnAsset := assetTestJob(models.SourceSonarrWebhook)
	withOwnAsset.Assets = []models.QueuedAsset{{StandaloneAsset: savedSeason2.StandaloneAsset}}
	kept := assetTestJob(models.SourceDownloadWindow)
	kept.KeepAssets = true
	siloRefresh := assetTestJob(models.SourceSiloPlugin)
	siloRefresh.PosterSets[0].SiloPick = &models.SiloPick{Refresh: true}

	tests := []struct {
		name       string
		job        models.DBSavedItem
		saved      []models.SavedAsset
		wantImages []string
		wantAssets int
		wantRow    bool // The set's season 2 poster replaces the saved one
	}{
		{"nothing saved", assetTestJob(models.SourceDownloadWindow), nil, []string{"p", "s1", "s2"}, 0, false},
		{"the Download Window replaces only season 2's poster", assetTestJob(models.SourceDownloadWindow), []models.SavedAsset{savedSeason2}, []string{"p", "s1", "s2"}, 0, true},
		{"the Download Window keeps it", kept, []models.SavedAsset{savedSeason2}, []string{"p", "s1"}, 0, false},
		{"a pick in Silo replaces it", assetTestJob(models.SourceSiloPlugin), []models.SavedAsset{savedSeason2}, []string{"p", "s1", "s2"}, 0, true},
		{"a Silo refresh keeps it", siloRefresh, []models.SavedAsset{savedSeason2}, []string{"p", "s1"}, 0, false},
		{"an upgrade keeps it without applying it again", assetTestJob(models.SourceAutoUpgrade), []models.SavedAsset{savedSeason2}, []string{"p", "s1"}, 0, false},
		{"a media server change applies it again", reapply(assetTestJob(models.SourceAutoDownload), false), []models.SavedAsset{savedSeason2}, []string{"s1"}, 1, false},
		{"a set change on MediUX keeps it", reapply(assetTestJob(models.SourceAutoDownload), true), []models.SavedAsset{savedSeason2}, []string{"s1"}, 0, false},
		{"one removed from MediUX lets the set's image through", reapply(assetTestJob(models.SourceAutoDownload), false), []models.SavedAsset{removed}, []string{"s1", "s2"}, 0, false},
		{"the job's own standalone image wins", withOwnAsset, nil, []string{"p", "s1"}, 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			plan := planSetImages(tt.job, tt.saved)
			got := imageIDs(plan.images[0])
			if len(got) != len(tt.wantImages) {
				t.Fatalf("images = %v, want %v", got, tt.wantImages)
			}
			for i := range got {
				if got[i] != tt.wantImages[i] {
					t.Fatalf("images = %v, want %v", got, tt.wantImages)
				}
			}
			if len(plan.assets) != tt.wantAssets {
				t.Errorf("assets = %+v, want %d", plan.assets, tt.wantAssets)
			}
			if tt.wantAssets > 0 && (plan.assets[0].ID != "a2" || plan.assets[0].ReasonTitle != "Season Added" || !plan.assets[0].AutoDownload) {
				t.Errorf("asset = %+v, want a2 applied again for the season", plan.assets[0])
			}
			_, replaced := plan.replaced[models.ImageSpot(savedSeason2.ImageFile)]
			if replaced != tt.wantRow {
				t.Errorf("replaced = %v, want %v", plan.replaced, tt.wantRow)
			}
		})
	}
}

func TestAssetSet(t *testing.T) {
	item := models.MediaItem{Type: "show"}
	assets := []models.QueuedAsset{
		{StandaloneAsset: models.StandaloneAsset{ImageFile: models.ImageFile{ID: "a", Type: "square_art"}, Creator: "sharivari"}, ReasonTitle: "Image Updated"},
		{StandaloneAsset: models.StandaloneAsset{ImageFile: models.ImageFile{ID: "b", Type: "season_poster", SeasonNumber: number(2)}, Creator: "sharivari"}},
	}
	set := assetSet(item, assets)
	if set.ID != "" || set.Creator != "sharivari" || set.Title != "Standalone images" || !set.SelectedTypes.SquareArt || !set.SelectedTypes.SeasonPoster {
		t.Errorf("set = %+v, want sharivari's standalone images without a set ID", set.BaseSetInfo)
	}
	// Both images are downloaded when only one has a reason
	if !set.Downloads(assets[0].ImageFile) || !set.Downloads(assets[1].ImageFile) {
		t.Errorf("only images = %+v, want both", set.OnlyImages)
	}

	groups := assetGroups(append(assets, models.QueuedAsset{StandaloneAsset: models.StandaloneAsset{ImageFile: models.ImageFile{ID: "c", Type: "poster"}, Creator: "willtong93"}}))
	if len(groups) != 2 || len(groups[0]) != 2 || groups[1][0].ID != "c" {
		t.Errorf("groups = %+v, want sharivari's two, then willtong93's", groups)
	}
}
