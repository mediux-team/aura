package mediaserver

import (
	"aura/cache"
	"aura/database"
	"aura/logging"
	"aura/models"
	"context"
	"testing"
)

func TestAddNewMoviesToCreatedCollections(t *testing.T) {
	previous := struct {
		movies func(context.Context, string) ([]string, logging.LogErrorInfo)
		list   func(context.Context, string) ([]database.CreatedCollection, logging.LogErrorInfo)
		forget func(context.Context, string, string) logging.LogErrorInfo
		add    func(context.Context, models.CollectionItem, []models.MediaItem) logging.LogErrorInfo
	}{collectionMovieIDs, listCreatedCollections, forgetCreatedCollection, addToMovieCollection}
	t.Cleanup(func() {
		collectionMovieIDs, listCreatedCollections, forgetCreatedCollection, addToMovieCollection = previous.movies, previous.list, previous.forget, previous.add
	})
	t.Cleanup(cache.CollectionsStore.ClearAllCollections)
	previousMembers, previousMovieCollection := loadCollectionMembers, movieCollection
	t.Cleanup(func() { loadCollectionMembers, movieCollection = previousMembers, previousMovieCollection })
	// MediUX: 120, 121 and 122 are in collection 119
	askedMovies := []string{}
	movieCollection = func(ctx context.Context, movieID string) (string, []string, logging.LogErrorInfo) {
		askedMovies = append(askedMovies, movieID)
		if movieID == "120" || movieID == "121" || movieID == "122" {
			return "119", []string{"120", "121", "122"}, logging.LogErrorInfo{}
		}
		return "", nil, logging.LogErrorInfo{}
	}
	// The deleted collection isn't on the media server
	loadCollectionMembers = func(ctx context.Context, collection *models.CollectionItem) logging.LogErrorInfo {
		return logging.LogErrorInfo{Message: "not found", Detail: map[string]any{"status_code": 404}}
	}

	listCreatedCollections = func(context.Context, string) ([]database.CreatedCollection, logging.LogErrorInfo) {
		return []database.CreatedCollection{
			{LibraryTitle: "Movies", TMDB_ID: "119", RatingKey: "900", Title: "The Lord of the Rings Collection"},
			{LibraryTitle: "Movies", TMDB_ID: "300", RatingKey: "gone", Title: "Deleted"},
		}, logging.LogErrorInfo{}
	}
	asked := []string{}
	collectionMovieIDs = func(ctx context.Context, id string) ([]string, logging.LogErrorInfo) {
		asked = append(asked, id)
		return []string{"120", "121", "122"}, logging.LogErrorInfo{}
	}
	var added []models.MediaItem
	addToMovieCollection = func(ctx context.Context, collection models.CollectionItem, items []models.MediaItem) logging.LogErrorInfo {
		if collection.RatingKey != "900" {
			t.Errorf("added to %+v", collection)
		}
		added = items
		return logging.LogErrorInfo{}
	}
	forgotten := ""
	forgetCreatedCollection = func(ctx context.Context, serverID, ratingKey string) logging.LogErrorInfo {
		forgotten = ratingKey
		return logging.LogErrorInfo{}
	}
	cache.CollectionsStore.SetAllCollections([]models.CollectionItem{{RatingKey: "900", Title: "The Lord of the Rings Collection", LibraryTitle: "Movies",
		MediaItems: []models.MediaItem{{TMDB_ID: "120"}}}})

	added0 := AddNewMoviesToCreatedCollections(context.Background(), []models.MediaItem{
		{Type: "movie", TMDB_ID: "121", LibraryTitle: "Movies", RatingKey: "r121"},    // New in the collection
		{Type: "movie", TMDB_ID: "120", LibraryTitle: "Movies", RatingKey: "r120"},    // Already in it
		{Type: "movie", TMDB_ID: "122", LibraryTitle: "4K Movies", RatingKey: "k122"}, // Another library
		{Type: "movie", TMDB_ID: "555", LibraryTitle: "Movies", RatingKey: "r555"},    // Not in the collection
		{Type: "show", TMDB_ID: "122", LibraryTitle: "Movies", RatingKey: "s122"},
	})
	if added0 != 1 || len(added) != 1 || added[0].RatingKey != "r121" {
		t.Fatalf("added %d: %+v", added0, added)
	}
	if cached, _ := cache.CollectionsStore.GetCollectionByRatingKey("900"); len(cached.MediaItems) != 2 {
		t.Errorf("cached members = %+v", cached.MediaItems)
	}
	// The collection that's gone from the media server is forgotten, and MediUX isn't asked about it.
	// More new movies than collections, so MediUX is asked about the collection
	if forgotten != "gone" || len(asked) != 1 || asked[0] != "119" || len(askedMovies) != 0 {
		t.Errorf("forgot %q, asked about %v and movies %v", forgotten, asked, askedMovies)
	}

	// Fewer new movies than collections, so MediUX is asked about the movie once and not about each collection
	asked, askedMovies, added = nil, nil, nil
	cache.CollectionsStore.SetAllCollections([]models.CollectionItem{
		{RatingKey: "900", Title: "The Lord of the Rings Collection", LibraryTitle: "Movies", MediaItems: []models.MediaItem{{TMDB_ID: "120"}}},
		{RatingKey: "901", Title: "Alien Collection", LibraryTitle: "Movies"},
		{RatingKey: "902", Title: "Toy Story Collection", LibraryTitle: "Movies"},
	})
	listCreatedCollections = func(context.Context, string) ([]database.CreatedCollection, logging.LogErrorInfo) {
		return []database.CreatedCollection{
			{LibraryTitle: "Movies", TMDB_ID: "8091", RatingKey: "901", Title: "Alien Collection"},
			{LibraryTitle: "Movies", TMDB_ID: "119", RatingKey: "900", Title: "The Lord of the Rings Collection"},
			{LibraryTitle: "Movies", TMDB_ID: "10194", RatingKey: "902", Title: "Toy Story Collection"},
		}, logging.LogErrorInfo{}
	}
	if n := AddNewMoviesToCreatedCollections(context.Background(), []models.MediaItem{{Type: "movie", TMDB_ID: "122", LibraryTitle: "Movies", RatingKey: "r122"}}); n != 1 ||
		len(added) != 1 || added[0].RatingKey != "r122" {
		t.Errorf("one new movie: added %d: %+v", n, added)
	}
	if len(askedMovies) != 1 || askedMovies[0] != "122" || len(asked) != 0 {
		t.Errorf("asked about movies %v and collections %v", askedMovies, asked)
	}
	// A new movie in no collection adds nothing
	added = nil
	if n := AddNewMoviesToCreatedCollections(context.Background(), []models.MediaItem{{Type: "movie", TMDB_ID: "555", LibraryTitle: "Movies", RatingKey: "r555"}}); n != 0 || added != nil {
		t.Errorf("movie in no collection: added %d: %+v", n, added)
	}

	// An empty collection isn't in aura's collections, its movies come from the media server and it isn't forgotten
	forgotten, added = "", nil
	loadCollectionMembers = func(ctx context.Context, collection *models.CollectionItem) logging.LogErrorInfo {
		collection.MediaItems = []models.MediaItem{}
		return logging.LogErrorInfo{}
	}
	cache.CollectionsStore.SetAllCollections([]models.CollectionItem{{RatingKey: "other", Title: "Other", LibraryTitle: "Movies"}})
	listCreatedCollections = func(context.Context, string) ([]database.CreatedCollection, logging.LogErrorInfo) {
		return []database.CreatedCollection{{LibraryTitle: "Movies", TMDB_ID: "119", RatingKey: "900", Title: "The Lord of the Rings Collection"}}, logging.LogErrorInfo{}
	}
	if n := AddNewMoviesToCreatedCollections(context.Background(), []models.MediaItem{{Type: "movie", TMDB_ID: "121", LibraryTitle: "Movies", RatingKey: "r121"}}); n != 1 || forgotten != "" {
		t.Errorf("empty collection: added %d, forgot %q", n, forgotten)
	}

	// Without new movies in a library with a created collection, MediUX isn't asked
	asked, askedMovies = nil, nil
	if AddNewMoviesToCreatedCollections(context.Background(), []models.MediaItem{{Type: "movie", TMDB_ID: "1", LibraryTitle: "4K Movies", RatingKey: "x"}}) != 0 || len(asked) != 0 || len(askedMovies) != 0 {
		t.Errorf("asked %v and movies %v", asked, askedMovies)
	}
}
