package utils

import (
	"aura/models"
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"
)

func summaryMovie(title, library string) models.MediaItem {
	return models.MediaItem{Title: title, Year: 2021, TMDB_ID: title, LibraryTitle: library, Type: "movie"}
}

func summarySet(reason string, ids ...string) (set models.DBPosterSetDetail, images []models.ImageFile) {
	for _, id := range ids {
		images = append(images, models.ImageFile{ID: id, Type: "poster"})
		set.OnlyImages = append(set.OnlyImages, models.QueuedImage{ID: id, Type: "poster", ReasonTitle: reason})
	}
	return set, images
}

func TestAutoDownloadSummary(t *testing.T) {
	updated, one := summarySet("Image Updated", "1")
	added, three := summarySet("Season Added", "1", "2", "3")

	summary := &AutoDownloadSummary{}
	summary.Add(summaryMovie("Dune", "Movies"), updated, DownloadOutcome{Applied: one})
	summary.Add(summaryMovie("Dune", "4K Movies"), updated, DownloadOutcome{Applied: one})
	summary.Add(summaryMovie("Alien", "Movies"), added, DownloadOutcome{Applied: three})
	// A second set of the same item is the same item
	summary.Add(summaryMovie("Alien", "Movies"), updated, DownloadOutcome{Applied: one})
	// Nothing happened
	summary.Add(summaryMovie("Heat", "Movies"), updated, DownloadOutcome{Warnings: []string{"nothing selected"}})

	vars := TemplateVars_AutoDownloadSummary(summary, models.SourceAutoDownload)
	want := `6 images were downloaded for 3 items.

Why:
- Image Updated: 3 images
- Season Added: 3 images

Items:
- Alien (2021): 4 images
- Dune (2021), Movies: 1 image
- Dune (2021), 4K Movies: 1 image`
	if vars["Reason"] != want {
		t.Errorf("reason = %s\nwant %s", vars["Reason"], want)
	}
	if vars["ReasonTitle"] != "6 Images Downloaded" || vars["ItemCount"] != "3" || vars["ImageCount"] != "6" || vars["FailedCount"] != "0" ||
		vars["Source"] != "Auto Download" || summary.Result() != ResultSuccess {
		t.Errorf("vars = %v, result %s", vars, summary.Result())
	}
}

func TestAutoDownloadSummaryFailures(t *testing.T) {
	set, images := summarySet("Image Updated", "1", "2")
	summary := &AutoDownloadSummary{Removed: 1, Restarted: true}
	summary.Add(summaryMovie("Dune", "Movies"), set, DownloadOutcome{Applied: images[:1], Failed: images[1:], FailedReasons: []string{"MediUX is down"}, Errors: []string{"poster: MediUX is down"}, Retrying: true})
	// The item wasn't found, without a reason
	summary.Add(summaryMovie("Alien", "Movies"), models.DBPosterSetDetail{}, DownloadOutcome{Errors: []string{""}})

	vars := TemplateVars_AutoDownloadSummary(summary, models.SourceUpdatedSets)
	for _, text := range []string{
		"1 image was downloaded for 1 item.",
		"Failed:\n- Dune (2021): 1 image, MediUX is down\n- Alien (2021): The download failed\naura will try 1 of them again automatically.",
		"1 download was removed from the Download Queue before finishing.",
		"aura restarted during this run",
	} {
		if !strings.Contains(vars["Reason"], text) {
			t.Errorf("reason doesn't have %q:\n%s", text, vars["Reason"])
		}
	}
	if vars["ReasonTitle"] != "1 Image Downloaded, 1 Image Failed" || summary.Result() != ResultWarning {
		t.Errorf("title = %q, result %s", vars["ReasonTitle"], summary.Result())
	}

	failed := &AutoDownloadSummary{}
	failed.Add(summaryMovie("Alien", "Movies"), models.DBPosterSetDetail{}, DownloadOutcome{Errors: []string{"not found"}})
	if title := TemplateVars_AutoDownloadSummary(failed, models.SourceAutoDownload)["ReasonTitle"]; title != "1 Item Failed to Download" || failed.Result() != ResultError {
		t.Errorf("title = %q, result %s", title, failed.Result())
	}
}

// A big run lists only some of its items
func TestAutoDownloadSummaryIsShort(t *testing.T) {
	set, images := summarySet("Movie Info Changed", "1", "2")
	summary := &AutoDownloadSummary{}
	for i := range 72 {
		summary.Add(summaryMovie(fmt.Sprintf("Movie %02d", i), "Movies"), set, DownloadOutcome{Applied: images})
	}
	reason := TemplateVars_AutoDownloadSummary(summary, models.SourceAutoDownload)["Reason"]
	if !strings.HasSuffix(reason, "- Movie 09 (2021): 2 images\n- 62 more") {
		t.Errorf("reason = %s", reason)
	}
	if n := utf8.RuneCountInString(reason); n > 900 {
		t.Errorf("reason has %d characters, Pushover allows 1024 in all", n)
	}
}
