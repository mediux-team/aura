package download

import (
	"aura/config"
	"aura/models"
	"fmt"
	"slices"
	"strings"
)

// FavoriteOrder adds followed creators to each ranking and removes hidden creators.
func FavoriteOrder(prefs config.Config_UserPreferences, creators []models.MediuxCreatorInfo) models.FavoriteOrder {
	hidden := map[string]bool{}
	for _, creator := range creators {
		if creator.Hide {
			hidden[strings.ToLower(creator.Username)] = true
		}
	}
	withFollowed := func(ranked []string) []string {
		favorites := slices.Clone(ranked)
		for _, creator := range creators {
			if creator.Follow && !creator.Hide && !slices.ContainsFunc(favorites, func(name string) bool { return strings.EqualFold(name, creator.Username) }) {
				favorites = append(favorites, creator.Username)
			}
		}
		return slices.DeleteFunc(favorites, func(name string) bool { return hidden[strings.ToLower(name)] })
	}

	order := models.FavoriteOrder{Main: withFollowed(prefs.FavoriteCreators)}
	for imageType, ranked := range prefs.FavoriteCreatorsByType {
		if len(ranked) == 0 {
			continue
		}
		if order.ByType == nil {
			order.ByType = map[string][]string{}
		}
		order.ByType[imageType] = withFollowed(ranked)
	}
	return order
}

// ResolveSharedTypes removes competing selections before downloading. Only types that
// can be downloaded in this run compete. Ties follow the saved order of the sets.
// The notes explain the changes for the Auto Download results.
func ResolveSharedTypes(updates []models.DBPosterSetDetail, candidates map[string]models.SelectedTypes, favorites func() models.FavoriteOrder) map[string][]string {
	newTypeSets := map[string][]int{}
	for i, update := range updates {
		for _, imageType := range candidates[update.ID].And(update.SelectedTypes).Names() {
			newTypeSets[imageType] = append(newTypeSets[imageType], i)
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
			if rankA, rankB := order.Rank(imageType, updates[a].Creator), order.Rank(imageType, updates[b].Creator); rankA != rankB {
				return rankA - rankB
			}
			return a - b
		})
		for _, i := range sets {
			if i == winner {
				continue
			}
			updates[i].SelectedTypes = updates[i].SelectedTypes.Without(imageType)
			lost[updates[i].ID] = append(lost[updates[i].ID], fmt.Sprintf(
				"%s went to set %s by %s, it got one in the same check", models.ImageTypeName(imageType), updates[winner].ID, updates[winner].Creator))
		}
	}
	return lost
}
