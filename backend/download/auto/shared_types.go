package autodownload

import (
	"aura/models"
	"fmt"
	"slices"
	"strings"
)

// oneSetPerNewType keeps an image type's first images to one set when several sets waiting on the type get one in the same
// check. The set of the higher favorite creator for the type wins, then the earlier saved set. The others stop selecting the
// type, and the reason says which set it went to.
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
			noteSharedTypeLoss(result, updates[i].ID, imageType, updates[winner].ID, creatorOf(updates[winner]))
		}
	}

	// A set with nothing left to download isn't queued, an empty list would download all of it
	return slices.DeleteFunc(updates, func(update models.DBPosterSetDetail) bool { return len(update.OnlyImages) == 0 })
}

// noteSharedTypeLoss adds to the set's reason that the type went to another set
func noteSharedTypeLoss(result *AutoDownloadResult, setID, imageType, winnerID, winnerCreator string) {
	if result == nil {
		return
	}
	for i := range result.Sets {
		if result.Sets[i].ID == setID {
			result.Sets[i].Reason = strings.TrimSpace(result.Sets[i].Reason + fmt.Sprintf(
				"\n%s went to set %s by %s, it got one in the same check", models.ImageTypeName(imageType), winnerID, winnerCreator))
		}
	}
}
