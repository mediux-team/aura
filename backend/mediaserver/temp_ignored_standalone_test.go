package mediaserver

import (
	"aura/models"
	"testing"
)

func TestWhatEndsIgnore(t *testing.T) {
	set := func(id string) models.SetRef {
		return models.SetRef{PosterSet: models.PosterSet{BaseSetInfo: models.BaseSetInfo{ID: id}}}
	}
	asset := func(id string) models.StandaloneAsset {
		return models.StandaloneAsset{ImageFile: models.ImageFile{ID: id, Type: "poster"}}
	}

	// Until a set: a set or a standalone image ends it
	untilSet := models.MediaItem{IgnoredMode: "until-set-available"}
	if sets, standalone := whatEndsIgnore(untilSet, nil, nil); len(sets)+len(standalone) != 0 {
		t.Error("nothing on MediUX should keep the ignore")
	}
	if _, standalone := whatEndsIgnore(untilSet, nil, []models.StandaloneAsset{asset("a")}); len(standalone) != 1 {
		t.Error("a standalone image should end the ignore")
	}

	// Until a new set: only the ones it didn't have
	untilNew := models.MediaItem{IgnoredMode: "until-new-set-available", IgnoredSets: []string{"1"}, IgnoredStandalone: []string{"a"}, IgnoredStandaloneRecorded: true}
	if sets, standalone := whatEndsIgnore(untilNew, []models.SetRef{set("1")}, []models.StandaloneAsset{asset("a")}); len(sets)+len(standalone) != 0 {
		t.Error("the same set and standalone image should keep the ignore")
	}
	if _, standalone := whatEndsIgnore(untilNew, []models.SetRef{set("1")}, []models.StandaloneAsset{asset("a"), asset("b")}); len(standalone) != 1 || standalone[0].ID != "b" {
		t.Errorf("new standalone = %v, want b", standalone)
	}
	// A set removed and another added is still a new set
	if sets, _ := whatEndsIgnore(untilNew, []models.SetRef{set("2")}, nil); len(sets) != 1 || sets[0].ID != "2" {
		t.Errorf("new set = %v, want 2", sets)
	}

	// Ignored before 1.1.0: its standalone images aren't known, so they don't end it
	old := models.MediaItem{IgnoredMode: "until-new-set-available", IgnoredSets: []string{"1"}}
	if sets, standalone := whatEndsIgnore(old, []models.SetRef{set("1")}, []models.StandaloneAsset{asset("a")}); len(sets)+len(standalone) != 0 {
		t.Error("an old ignore shouldn't end on standalone images it had")
	}

	// Always ignored never ends
	if sets, standalone := whatEndsIgnore(models.MediaItem{IgnoredMode: "always"}, []models.SetRef{set("1")}, []models.StandaloneAsset{asset("a")}); len(sets)+len(standalone) != 0 {
		t.Error("always ignored shouldn't end")
	}
}
