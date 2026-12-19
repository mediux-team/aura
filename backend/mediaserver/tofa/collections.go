package tofa

import (
	"aura/cache"
	"aura/config"
	"aura/logging"
	"aura/mediux"
	"aura/models"
	"aura/utils"
	"aura/utils/httpx"
	"context"
	"fmt"
	"strconv"
	"strings"

	"golang.org/x/text/cases"
	"golang.org/x/text/language"
)

// Tofa's collections are for the whole server, so each one is shown in the library with most of its movies

func getCollections(ctx context.Context, msConfig config.Config_MediaServer) ([]TofaCollectionSummary, logging.LogErrorInfo) {
	u, err := apiURL(msConfig.URL, "collections")
	if err != nil {
		message, help, detail := logging.Error_BaseUrlParsing(err)
		return nil, logging.LogErrorInfo{Message: message, Help: help, Detail: detail}
	}
	_, respBody, Err := makeRequest(httpx.Reusable(ctx), msConfig, u.String(), "GET", nil)
	if Err.Message != "" {
		return nil, Err
	}
	var collectionsResp TofaCollectionsResponse
	Err = httpx.DecodeResponseToJSON(ctx, respBody, &collectionsResp, "Tofa Collections Response")
	if Err.Message != "" {
		return nil, Err
	}
	return collectionsResp.Collections, logging.LogErrorInfo{}
}

func getCollection(ctx context.Context, msConfig config.Config_MediaServer, collectionID string) (TofaCollection, logging.LogErrorInfo) {
	var collection TofaCollection
	u, err := apiURL(msConfig.URL, "collections", collectionID)
	if err != nil {
		message, help, detail := logging.Error_BaseUrlParsing(err)
		return collection, logging.LogErrorInfo{Message: message, Help: help, Detail: detail}
	}
	_, respBody, Err := makeRequest(httpx.Reusable(ctx), msConfig, u.String(), "GET", nil)
	if Err.Message != "" {
		return collection, Err
	}
	Err = httpx.DecodeResponseToJSON(ctx, respBody, &collection, "Tofa Collection Response")
	return collection, Err
}

// localMovies is the collection's movies on the server, by library ID
func localMovies(ctx context.Context, msConfig config.Config_MediaServer, collection TofaCollection) map[string][]string {
	byLibrary := map[string][]string{}
	for _, collectionItem := range collection.Items {
		if collectionItem.LocalMediaID == "" || collectionItem.Type != "movie" {
			continue
		}
		info, Err := getItemInfo(ctx, msConfig, collectionItem.LocalMediaID)
		if Err.Message != "" || info.LibraryID == "" {
			continue
		}
		byLibrary[info.LibraryID] = append(byLibrary[info.LibraryID], collectionItem.LocalMediaID)
	}
	return byLibrary
}

// mainLibrary is the library with most of the collection's movies, the first by ID when tied
func mainLibrary(byLibrary map[string][]string) string {
	best := ""
	for libraryID, movies := range byLibrary {
		if best == "" || len(movies) > len(byLibrary[best]) || (len(movies) == len(byLibrary[best]) && libraryID < best) {
			best = libraryID
		}
	}
	return best
}

func (t *Tofa) GetMovieCollections(ctx context.Context, library models.LibrarySection) (collections []models.CollectionItem, Err logging.LogErrorInfo) {
	ctx, logAction := logging.AddSubActionToContext(ctx, fmt.Sprintf("Tofa: Fetching Movie Collections for Library '%s' [ID: %s]", library.Title, library.ID), logging.LevelDebug)
	defer logAction.Complete()

	collections = []models.CollectionItem{}
	if library.Type != "movie" {
		logAction.SetOutcome("not a movie library")
		return collections, logging.LogErrorInfo{}
	}

	summaries, Err := getCollections(ctx, t.Config)
	if Err.Message != "" {
		logAction.SetErrorFromInfo(Err)
		return collections, *logAction.Error
	}

	syncItemInfo(ctx, t.Config)
	for _, summary := range summaries {
		if summary.ItemCount < 1 {
			continue
		}
		collection, Err := getCollection(ctx, t.Config, summary.ID)
		if Err.Message != "" {
			logAction.AppendWarning(fmt.Sprintf("skipped '%s'", summary.Name), Err.Message)
			continue
		}
		byLibrary := localMovies(ctx, t.Config, collection)
		if mainLibrary(byLibrary) != library.ID {
			continue
		}
		collectionItem := models.CollectionItem{
			RatingKey:    collection.ID,
			Index:        collection.ID,
			Title:        collection.Name,
			Summary:      collection.Overview,
			ChildCount:   len(byLibrary[library.ID]),
			LibraryTitle: library.Title,
		}
		if collection.TMDBCollectionID > 0 {
			collectionItem.TMDB_ID = strconv.Itoa(collection.TMDBCollectionID)
		}

		// Update the collections cache
		cache.CollectionsStore.UpsertCollection(&collectionItem)
		collections = append(collections, collectionItem)
	}
	logAction.SetOutcomef("%d collections", len(collections))
	return collections, logging.LogErrorInfo{}
}

func (t *Tofa) GetMovieCollectionChildrenItems(ctx context.Context, collectionItem *models.CollectionItem) (Err logging.LogErrorInfo) {
	ctx, logAction := logging.AddSubActionToContext(ctx, fmt.Sprintf(
		"Tofa: Fetching Collection Children for '%s' | %s [%s | %s]",
		collectionItem.Title, collectionItem.LibraryTitle, collectionItem.TMDB_ID, collectionItem.RatingKey,
	), logging.LevelTrace)
	defer logAction.Complete()

	collection, Err := getCollection(ctx, t.Config, collectionItem.RatingKey)
	if Err.Message != "" {
		logAction.SetErrorFromInfo(Err)
		return *logAction.Error
	}

	// The items are in the library cache, by Tofa's media ID
	store := libraryStore(t.Config)
	items := []models.MediaItem{}
	for _, tofaItem := range collection.Items {
		if tofaItem.LocalMediaID == "" || tofaItem.Type != "movie" {
			continue
		}
		item, found := store.GetMediaItemFromSectionByRatingKey(collectionItem.LibraryTitle, tofaItem.LocalMediaID)
		if !found {
			continue
		}
		itemCopy := *item
		cache.CollectionsStore.UpdateMediaItemInCollectionByIndex(collectionItem.Index, &itemCopy)
		items = append(items, itemCopy)
	}

	collectionItem.MediaItems = items
	logAction.SetOutcomef("%d movies", len(items))
	return logging.LogErrorInfo{}
}

func (t *Tofa) GetCollectionItemImage(ctx context.Context, collectionItem *models.CollectionItem, imageType string) (imageData []byte, Err logging.LogErrorInfo) {
	ctx, logAction := logging.AddSubActionToContext(ctx, fmt.Sprintf("Tofa: Fetching %s for Collection '%s'", imageType, collectionItem.Title), logging.LevelDebug)
	defer logAction.Complete()

	collection, Err := getCollection(ctx, t.Config, collectionItem.RatingKey)
	if Err.Message != "" {
		logAction.SetErrorFromInfo(Err)
		return nil, *logAction.Error
	}
	imagePath := collection.PosterURL
	if imageType == "backdrop" {
		imagePath = collection.BackdropURL
	}
	// Only images on the server, not on another site
	if imagePath == "" || strings.Contains(imagePath, "://") {
		logAction.SetError("Tofa Server does not have this image", "The collection may not have this image yet",
			map[string]any{"collection": collectionItem.Title, "image_type": imageType})
		return nil, *logAction.Error
	}
	imageData, Err = getCachedImage(ctx, t.Config, imagePath)
	if Err.Message != "" {
		logAction.SetErrorFromInfo(Err)
		return nil, *logAction.Error
	}
	return imageData, logging.LogErrorInfo{}
}

func (t *Tofa) ApplyCollectionImage(ctx context.Context, collectionItem *models.CollectionItem, imageFile models.ImageFile) (Err logging.LogErrorInfo) {
	ctx, logAction := logging.AddSubActionToContext(ctx, fmt.Sprintf(
		"Tofa: Applying %s Image to Collection '%s' | %s [%s]",
		cases.Title(language.English).String(imageFile.Type), collectionItem.Title, collectionItem.LibraryTitle, collectionItem.RatingKey,
	), logging.LevelDebug)
	defer logAction.Complete()

	// Tofa collections only have a poster and backdrop
	if !models.MediaServerTakesImage(t.Config.Type, imageFile.Type) {
		logAction.SetOutcome(utils.NotTakenOutcome(t.Config.Type, imageFile, false))
		return logging.LogErrorInfo{}
	}
	kind := map[string]string{"collection_poster": "poster", "collection_backdrop": "backdrop"}[imageFile.Type]
	if kind == "" {
		logAction.SetError("Unsupported image type for a Tofa collection", "Tofa collections have a poster and backdrop",
			map[string]any{"image_type": imageFile.Type})
		return *logAction.Error
	}

	imageData, contentType, Err := mediux.GetImage(ctx, imageFile, mediux.ImageQualityOriginal, collectionItem.Title)
	if Err.Message != "" {
		logAction.SetErrorFromInfo(Err)
		return *logAction.Error
	}

	u, err := apiURL(t.Config.URL, "collections", collectionItem.RatingKey, "artwork", kind)
	if err != nil {
		logAction.SetError(logging.Error_BaseUrlParsing(err))
		return *logAction.Error
	}
	body, formType, err := imageForm(imageFile, imageData, contentType)
	if err != nil {
		logAction.SetError("Failed to build the image request", "", map[string]any{"error": err.Error()})
		return *logAction.Error
	}
	_, _, Err = makeRequestWithHeaders(ctx, t.Config, u.String(), "PUT", body, map[string]string{"Content-Type": formType})
	if Err.Message != "" {
		logAction.SetErrorFromInfo(Err)
		return *logAction.Error
	}
	return logging.LogErrorInfo{}
}

// Creating collections needs a full admin key, which aura doesn't ask for

func collectionsNotSupported() logging.LogErrorInfo {
	return logging.LogErrorInfo{
		Message: "Creating collections isn't supported on Tofa yet",
		Help:    "Tofa makes collections from TMDB on its own",
	}
}

func (t *Tofa) CreateMovieCollection(ctx context.Context, library models.LibrarySection, title string, tmdbID string, overview string, items []models.MediaItem) (collection models.CollectionItem, Err logging.LogErrorInfo) {
	return collection, collectionsNotSupported()
}

func (t *Tofa) SetCollectionSummary(ctx context.Context, collection models.CollectionItem, summary string) (Err logging.LogErrorInfo) {
	return collectionsNotSupported()
}

func (t *Tofa) AddToMovieCollection(ctx context.Context, collection models.CollectionItem, items []models.MediaItem) (Err logging.LogErrorInfo) {
	return collectionsNotSupported()
}
