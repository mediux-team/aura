package autodownload

import (
	"aura/models"
	"slices"
	"strings"
	"testing"
)

func TestOneSetPerNewType(t *testing.T) {
	item := models.MediaItem{TMDB_ID: "1", Type: "movie"}
	logo := models.SelectedTypes{Poster: true, Logo: true}
	set := func(id, creator string, imageTypes ...string) models.DBPosterSetDetail {
		images := []models.ImageFile{}
		for _, imageType := range imageTypes {
			images = append(images, models.ImageFile{ID: id + "-" + imageType, Type: imageType, ItemTMDB_ID: "1"})
		}
		return models.DBPosterSetDetail{PosterSet: models.PosterSet{BaseSetInfo: models.BaseSetInfo{ID: id, Creator: creator}, Images: images}, SelectedTypes: logo}
	}
	update := func(saved models.DBPosterSetDetail, imageTypes ...string) models.DBPosterSetDetail {
		for _, imageType := range imageTypes {
			saved.OnlyImages = append(saved.OnlyImages, models.QueuedImage{ID: saved.ID + "-new-" + imageType, Type: imageType})
		}
		return saved
	}
	asked := 0
	favorites := func(list ...string) func() models.FavoriteOrder {
		return func() models.FavoriteOrder {
			asked++
			return models.FavoriteOrder{Main: list}
		}
	}

	// Both sets get their first logo, the favorite creator's set keeps it
	a, b := set("a", "alpha", "poster"), set("b", "bravo", "poster")
	result := AutoDownloadResult{Sets: []AutoDownloadSetResult{{ID: "a", Reason: "2 images queued"}, {ID: "b"}}}
	got := oneSetPerNewType(item, []models.DBPosterSetDetail{a, b}, []models.DBPosterSetDetail{update(a, "logo", "poster"), update(b, "logo")}, favorites("bravo"), &result)
	hasLogo := func(update models.DBPosterSetDetail) bool {
		return slices.ContainsFunc(update.OnlyImages, func(i models.QueuedImage) bool { return i.Type == "logo" })
	}
	if len(got) != 2 || got[0].ID != "a" || got[0].SelectedTypes.Logo || hasLogo(got[0]) || !got[1].SelectedTypes.Logo || !hasLogo(got[1]) {
		t.Errorf("a keeps its poster without the logo and b gets the logo, got %+v", got)
	}
	if !strings.Contains(result.Sets[0].Reason, "Logo went to set b by bravo") {
		t.Errorf("a's reason = %q", result.Sets[0].Reason)
	}

	// Without a favorite, the earlier set keeps it, and B, with nothing else, isn't queued
	got = oneSetPerNewType(item, []models.DBPosterSetDetail{a, b}, []models.DBPosterSetDetail{update(a, "logo"), update(b, "logo")}, favorites(), nil)
	if len(got) != 1 || got[0].ID != "a" || !got[0].SelectedTypes.Logo {
		t.Errorf("the earlier set keeps the logo, got %+v", got)
	}

	// A set that already had a logo isn't getting its first one, so nothing changes and favorites aren't asked for
	asked = 0
	withLogo := set("c", "charlie", "poster", "logo")
	got = oneSetPerNewType(item, []models.DBPosterSetDetail{a, withLogo}, []models.DBPosterSetDetail{update(a, "logo"), update(withLogo, "logo")}, favorites(), nil)
	if len(got) != 2 || !got[0].SelectedTypes.Logo || !got[1].SelectedTypes.Logo || asked != 0 {
		t.Errorf("an updated logo isn't a first one, got %+v, asked %d", got, asked)
	}
}
