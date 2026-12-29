package utils

import (
	"aura/config"
	"aura/models"
	"cmp"
	"fmt"
	"slices"
	"strings"
)

// The most items and failures a summary lists, so it stays short on every provider
const (
	summaryItems    = 10
	summaryFailures = 5
)

// AutoDownloadSummary is what one Auto Download run downloaded, for its summary notification
type AutoDownloadSummary struct {
	Removed   int  // Downloads removed from the Download Queue before they finished
	Restarted bool // aura restarted during the run, so the downloads before that aren't counted

	items   []*summaryItem
	reasons []*summaryCount
}

type summaryItem struct {
	key, name, library string
	downloaded, failed int
	reason             string // Why it failed, the first one
	retrying           bool   // aura tries it again automatically
}

type summaryCount struct {
	name  string
	count int
}

// Add counts what a download did with one of the item's sets
func (s *AutoDownloadSummary) Add(item models.MediaItem, set models.DBPosterSetDetail, o DownloadOutcome) {
	if o.Empty() {
		return
	}
	entry := s.item(item)
	entry.downloaded += len(o.Applied)
	entry.failed += len(o.Failed)
	if entry.reason == "" && (len(o.Failed) > 0 || len(o.Errors) > 0) {
		reasons := slices.Concat(o.FailedReasons, o.Errors, []string{"The download failed"})
		entry.reason = cmp.Or(reasons...)
	}
	entry.retrying = entry.retrying || o.Retrying
	for _, image := range o.Applied {
		queued, _ := set.QueuedImage(image)
		name := cmp.Or(queued.ReasonTitle, "Image Updated")
		i := slices.IndexFunc(s.reasons, func(r *summaryCount) bool { return r.name == name })
		if i < 0 {
			s.reasons = append(s.reasons, &summaryCount{name: name})
			i = len(s.reasons) - 1
		}
		s.reasons[i].count++
	}
}

func (s *AutoDownloadSummary) item(item models.MediaItem) *summaryItem {
	key := item.Type + "|" + item.TMDB_ID + "|" + item.LibraryTitle + "|" + item.Edition
	for _, entry := range s.items {
		if entry.key == key {
			return entry
		}
	}
	name := item.Title
	if item.Year > 0 {
		name = fmt.Sprintf("%s (%d)", item.Title, item.Year)
	}
	entry := &summaryItem{key: key, name: name, library: item.LibraryTitle}
	s.items = append(s.items, entry)
	return entry
}

// counts is how many images downloaded and for how many items, how many images failed, and the items with a failure
func (s *AutoDownloadSummary) counts() (images, items, failedImages int, failed []*summaryItem) {
	for _, entry := range s.items {
		images += entry.downloaded
		failedImages += entry.failed
		if entry.downloaded > 0 {
			items++
		}
		if entry.reason != "" {
			failed = append(failed, entry)
		}
	}
	return images, items, failedImages, failed
}

// Empty is whether the run downloaded nothing and nothing failed, which doesn't send a summary
func (s *AutoDownloadSummary) Empty() bool {
	return len(s.items) == 0
}

// Result is an error when everything failed, a warning when some of it did, otherwise a success
func (s *AutoDownloadSummary) Result() string {
	images, _, _, failed := s.counts()
	switch {
	case len(failed) == 0:
		return ResultSuccess
	case images > 0:
		return ResultWarning
	default:
		return ResultError
	}
}

// label is the item's name, with its library when another item in the summary has the same name
func (s *AutoDownloadSummary) label(entry *summaryItem) string {
	for _, other := range s.items {
		if other != entry && other.name == entry.name && entry.library != "" {
			return entry.name + ", " + entry.library
		}
	}
	return entry.name
}

// listSome is a list of the lines, ending with how many more there are
func listSome(lines []string, most int) string {
	if len(lines) > most {
		lines = append(lines[:most:most], fmt.Sprintf("%d more", len(lines)-most))
	}
	return bulletList(lines)
}

// TemplateVars_AutoDownloadSummary is the variables of an Auto Download run's summary, source is what started the run
func TemplateVars_AutoDownloadSummary(s *AutoDownloadSummary, source string) map[string]string {
	images, items, failedImages, failed := s.counts()

	paragraphs := []string{}
	if images > 0 {
		verb := "were"
		if images == 1 {
			verb = "was"
		}
		paragraphs = append(paragraphs, fmt.Sprintf("%s %s downloaded for %s.", countText(images, "image", "images"), verb, countText(items, "item", "items")))

		reasons := slices.Clone(s.reasons)
		slices.SortStableFunc(reasons, func(a, b *summaryCount) int { return cmp.Compare(b.count, a.count) })
		lines := []string{}
		for _, reason := range reasons {
			lines = append(lines, fmt.Sprintf("%s: %s", reason.name, countText(reason.count, "image", "images")))
		}
		paragraphs = append(paragraphs, "Why:\n"+bulletList(lines))

		// The items with the most images first
		downloaded := slices.DeleteFunc(slices.Clone(s.items), func(entry *summaryItem) bool { return entry.downloaded == 0 })
		slices.SortStableFunc(downloaded, func(a, b *summaryItem) int {
			return cmp.Or(cmp.Compare(b.downloaded, a.downloaded), strings.Compare(a.name, b.name))
		})
		lines = []string{}
		for _, entry := range downloaded {
			lines = append(lines, fmt.Sprintf("%s: %s", s.label(entry), countText(entry.downloaded, "image", "images")))
		}
		paragraphs = append(paragraphs, "Items:\n"+listSome(lines, summaryItems))
	}
	if len(failed) > 0 {
		lines, retrying := []string{}, 0
		for _, entry := range failed {
			if entry.retrying {
				retrying++
			}
			line := s.label(entry) + ": "
			if entry.failed > 0 {
				line += countText(entry.failed, "image", "images") + ", "
			}
			lines = append(lines, line+entry.reason)
		}
		text := "Failed:\n" + listSome(lines, summaryFailures)
		switch {
		case retrying == len(failed):
			text += fmt.Sprintf("\n%s will try again automatically.", config.AppName)
		case retrying > 0:
			text += fmt.Sprintf("\n%s will try %d of them again automatically.", config.AppName, retrying)
		}
		paragraphs = append(paragraphs, text)
	}
	if s.Removed > 0 {
		paragraphs = append(paragraphs, countText(s.Removed, "download was", "downloads were")+" removed from the Download Queue before finishing.")
	}
	if s.Restarted {
		paragraphs = append(paragraphs, fmt.Sprintf("%s restarted during this run, so downloads that finished before that aren't counted.", config.AppName))
	}

	failedText := countText(failedImages, "Image", "Images")
	if failedImages == 0 {
		failedText = countText(len(failed), "Item", "Items")
	}
	title := countText(images, "Image", "Images") + " Downloaded"
	switch {
	case len(failed) > 0 && images > 0:
		title += ", " + failedText + " Failed"
	case len(failed) > 0:
		title = failedText + " Failed to Download"
	}
	return MergeTemplateVars(BaseTemplateVars(), map[string]string{
		"ItemCount":   fmt.Sprintf("%d", items),
		"ImageCount":  fmt.Sprintf("%d", images),
		"FailedCount": fmt.Sprintf("%d", failedImages),
		"ReasonTitle": title,
		"Reason":      strings.Join(paragraphs, "\n\n"),
		"Source":      models.SourceLabel(source),
	})
}
