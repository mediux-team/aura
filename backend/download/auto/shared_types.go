package autodownload

import (
	"aura/download"
	"aura/models"
	"slices"
	"strings"
)

// oneSetPerNewType keeps an image type's first images to one set when several sets waiting on the type get one in the same
// check. The set of the higher favorite creator for the type wins, then the earlier saved set. The others stop selecting the
// type, and their result says what they still download and which set the type went to.
func oneSetPerNewType(item models.MediaItem, saved []models.DBPosterSetDetail, updates []models.DBPosterSetDetail,
	favorites func() models.FavoriteOrder, result *AutoDownloadResult) []models.DBPosterSetDetail {
	hadImages := map[string]models.SelectedTypes{}
	// The saved set's creator, MediUX's copy of the set may not have one
	creators := map[string]string{}
	for _, set := range saved {
		hadImages[set.ID] = models.TypesWithImages(item, set.Images)
		creators[set.ID] = set.Creator
	}
	candidates := map[string]models.SelectedTypes{}
	for i, update := range updates {
		if update.Creator == "" {
			updates[i].Creator = creators[update.ID]
		}
		for _, image := range update.OnlyImages {
			if !hadImages[update.ID].Has(image.Type) {
				candidates[update.ID] = candidates[update.ID].With(image.Type)
			}
		}
	}

	lost := download.ResolveSharedTypes(updates, candidates, favorites)
	for i, update := range updates {
		if notes, ok := lost[update.ID]; ok {
			updates[i].OnlyImages = slices.DeleteFunc(update.OnlyImages, func(image models.QueuedImage) bool {
				return !update.SelectedTypes.Has(image.Type)
			})
			rewriteSetResult(result, updates[i], notes)
		}
	}

	// A set with nothing left to download isn't queued, an empty list would download all of it
	return slices.DeleteFunc(updates, func(update models.DBPosterSetDetail) bool { return len(update.OnlyImages) == 0 })
}

// rewriteSetResult says what a set that lost types still downloads, or that it was skipped, then where the types went
func rewriteSetResult(result *AutoDownloadResult, update models.DBPosterSetDetail, notes []string) {
	if result == nil {
		return
	}
	imageByID := map[string]models.ImageFile{}
	for _, image := range update.Images {
		imageByID[image.ID] = image
	}
	queued := []ImageFileWithReason{}
	for _, image := range update.OnlyImages {
		file, ok := imageByID[image.ID]
		if !ok {
			file = models.ImageFile{ID: image.ID, Type: image.Type}
		}
		queued = append(queued, ImageFileWithReason{ImageFile: file, ReasonTitle: image.ReasonTitle})
	}
	for i := range result.Sets {
		if result.Sets[i].ID != update.ID {
			continue
		}
		if len(queued) == 0 {
			result.Sets[i].Result = "skipped"
			result.Sets[i].Reason = strings.Join(append([]string{"No images to download"}, notes...), "\n")
		} else {
			result.Sets[i].Reason = strings.Join(append([]string{queuedReason(queued)}, notes...), "\n")
		}
	}
	getOverallResults(result)
}
