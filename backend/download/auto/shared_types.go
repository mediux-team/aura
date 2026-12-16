package autodownload

import (
	"aura/models"
	"fmt"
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
	creatorOf := func(update models.DBPosterSetDetail) string {
		if creator := creators[update.ID]; creator != "" {
			return creator
		}
		return update.Creator
	}

	// The sets getting their first images of each type
	newTypeSets := map[string][]int{}
	for i, update := range updates {
		seen := map[string]bool{}
		for _, image := range update.OnlyImages {
			if !seen[image.Type] && update.SelectedTypes.Has(image.Type) && !hadImages[update.ID].Has(image.Type) {
				seen[image.Type] = true
				newTypeSets[image.Type] = append(newTypeSets[image.Type], i)
			}
		}
	}

	var order *models.FavoriteOrder
	// The types each set lost, and to which set, for its result
	lost := map[string][]string{}
	for _, imageType := range models.ItemImageTypes {
		sets := newTypeSets[imageType]
		if len(sets) < 2 {
			continue
		}
		if order == nil {
			o := favorites()
			order = &o
		}
		winner := slices.MinFunc(sets, func(a, b int) int {
			if rankA, rankB := order.Rank(imageType, creatorOf(updates[a])), order.Rank(imageType, creatorOf(updates[b])); rankA != rankB {
				return rankA - rankB
			}
			return a - b
		})
		for _, i := range sets {
			if i == winner {
				continue
			}
			updates[i].SelectedTypes = updates[i].SelectedTypes.Without(imageType)
			updates[i].OnlyImages = slices.DeleteFunc(updates[i].OnlyImages, func(image models.QueuedImage) bool { return image.Type == imageType })
			lost[updates[i].ID] = append(lost[updates[i].ID], fmt.Sprintf(
				"%s went to set %s by %s, it got one in the same check", models.ImageTypeName(imageType), updates[winner].ID, creatorOf(updates[winner])))
		}
	}
	for _, update := range updates {
		if notes, ok := lost[update.ID]; ok {
			rewriteSetResult(result, update, notes)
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
