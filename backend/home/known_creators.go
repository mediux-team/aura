package home

import (
	"aura/config"
	"aura/database"
	"aura/logging"
	"context"
	"strings"
)

// The creators with something saved or downloaded before, replaced in tests
var getUsedCreators = database.GetUsedCreators

// knownCreators is the creators who aren't new to you, lowercase: the ones you've saved or downloaded from,
// your favorite creators and the ones you follow on MediUX
func knownCreators(ctx context.Context) (map[string]bool, logging.LogErrorInfo) {
	known, Err := getUsedCreators(ctx)
	if Err.Message != "" {
		return nil, Err
	}
	add := func(creators []string) {
		for _, creator := range creators {
			known[strings.ToLower(creator)] = true
		}
	}
	prefs := config.Current.UserPreferences
	add(prefs.FavoriteCreators)
	for _, ranked := range prefs.FavoriteCreatorsByType {
		add(ranked)
	}
	// Without the followed creators, the rest still count
	if creators, Err := getFollowedAndHidden(ctx); Err.Message == "" {
		for _, creator := range creators {
			if creator.Follow {
				known[strings.ToLower(creator.Username)] = true
			}
		}
	}
	return known, logging.LogErrorInfo{}
}

// firstPerCreator keeps each creator's first set
func firstPerCreator(sets []NewSet) []NewSet {
	seen := map[string]bool{}
	kept := []NewSet{}
	for _, set := range sets {
		creator := strings.ToLower(set.SetCreator)
		if seen[creator] {
			continue
		}
		seen[creator] = true
		kept = append(kept, set)
	}
	return kept
}
