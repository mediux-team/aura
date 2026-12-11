package cache

import (
	"sync"
)

var MediuxItems *MediuxItemCache

// MediuxTitle is a title in MediUX's title index, with when it last changed
type MediuxTitle struct {
	HasSets          bool
	UpdatedAt        string // Its details
	ArtworkUpdatedAt string // Its sets and their images
}

// MediuxItemCache is the movies, shows and collections in MediUX's title index, with or without sets
type MediuxItemCache struct {
	items    map[string]map[string]MediuxTitle // Key: ItemType, then TMDB ID
	complete bool                              // Every chunk of the index was read, so a title that isn't here isn't on MediUX
	mu       sync.RWMutex
}

func NewMediuxItemCache() *MediuxItemCache {
	return &MediuxItemCache{
		items: make(map[string]map[string]MediuxTitle),
	}
}

func init() {
	MediuxItems = NewMediuxItemCache()
}

// StoreMediuxItems replaces the titles, by item type (movie, show or collection) and TMDB ID
func (c *MediuxItemCache) StoreMediuxItems(indexTitles map[string]map[string]MediuxTitle, complete bool) {
	items := map[string]map[string]MediuxTitle{}
	for itemType, titles := range indexTitles {
		items[itemType] = map[string]MediuxTitle{}
		for id, title := range titles {
			if id != "" {
				items[itemType][id] = title
			}
		}
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	c.items = items
	c.complete = complete
}

// GetCountMediuxItems is how many movies and shows have sets
func (c *MediuxItemCache) GetCountMediuxItems() (movieCount int, showsCount int) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	count := func(titles map[string]MediuxTitle) (n int) {
		for _, title := range titles {
			if title.HasSets {
				n++
			}
		}
		return n
	}
	return count(c.items["movie"]), count(c.items["show"])
}

// CheckItemExists is whether the title has sets on MediUX
func (c *MediuxItemCache) CheckItemExists(itemType string, tmdbID string) bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.items[itemType][tmdbID].HasSets
}

// HasNoSets is whether the whole index was read and says the title has no sets, or isn't on MediUX
func (c *MediuxItemCache) HasNoSets(itemType string, tmdbID string) bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	ids, loaded := c.items[itemType]
	if !c.complete || !loaded {
		return false
	}
	return !ids[tmdbID].HasSets
}

// Title is a title in the index, with or without sets, with when it last changed
func (c *MediuxItemCache) Title(itemType string, tmdbID string) (MediuxTitle, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	title, found := c.items[itemType][tmdbID]
	return title, found
}
