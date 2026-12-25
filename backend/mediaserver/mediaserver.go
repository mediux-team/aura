package mediaserver

import (
	"aura/cache"
	"aura/config"
	"aura/logging"
	"aura/mediaserver/artwork"
	"aura/mediaserver/ej"
	"aura/mediaserver/localimage"
	"aura/mediaserver/plex"
	"aura/mediaserver/silo"
	"aura/mediaserver/tofa"
	"aura/mediux"
	"aura/models"
	"aura/utils"
	"context"
	"fmt"
	"sync"
)

type MediaServerInterface interface {
	// Test Connection (returns the Server Version if connection is successful)
	TestConnection(ctx context.Context, msConfig config.Config_MediaServer) (connectionOk bool, serverName string, serverVersion string, Err logging.LogErrorInfo)

	// Get Admin User (this is for Emby/Jellyfin/Silo)
	GetAdminUser(ctx context.Context, msConfig config.Config_MediaServer) (userID string, Err logging.LogErrorInfo)

	///////////////////////////////////////////////////////////////////////////////////////////////////////////////////

	// Get a list of all library sections
	GetLibrarySections(ctx context.Context, msConfig config.Config_MediaServer) (sections []models.LibrarySection, Err logging.LogErrorInfo)

	// Get full details about a specific library section
	GetLibrarySectionDetails(ctx context.Context, library *models.LibrarySection) (found bool, Err logging.LogErrorInfo)

	// Get items in a specific library section, the section's total and how many entries were sent
	GetLibrarySectionItems(ctx context.Context, section models.LibrarySection, sectionStartIndex string, limit string) (items []models.MediaItem, totalSize int, fetched int, Err logging.LogErrorInfo)

	// Get items in a specific library section, newest first
	GetNewestLibrarySectionItems(ctx context.Context, section models.LibrarySection, sectionStartIndex string, limit string) (items []models.MediaItem, totalSize int, fetched int, Err logging.LogErrorInfo)

	// Get Movie Collections for a specific library section
	GetMovieCollections(ctx context.Context, section models.LibrarySection) (collections []models.CollectionItem, Err logging.LogErrorInfo)

	///////////////////////////////////////////////////////////////////////////////////////////////////////////////////

	// Get the image for a specific media item
	GetMediaItemImage(ctx context.Context, item *models.MediaItem, imageRatingKey string, imageType string) (imageData []byte, Err logging.LogErrorInfo)

	// Get the image for a specific media item
	GetCollectionItemImage(ctx context.Context, item *models.CollectionItem, imageType string) (imageData []byte, Err logging.LogErrorInfo)

	///////////////////////////////////////////////////////////////////////////////////////////////////////////////////

	// Get a collection's children items
	GetMovieCollectionChildrenItems(ctx context.Context, collection *models.CollectionItem) (Err logging.LogErrorInfo)

	///////////////////////////////////////////////////////////////////////////////////////////////////////////////////

	// Get full details about a specific media item
	GetMediaItemDetails(ctx context.Context, item *models.MediaItem) (found bool, Err logging.LogErrorInfo)

	// The item's page in the media server's web app
	ItemPageURL(ctx context.Context, item models.MediaItem) (string, logging.LogErrorInfo)

	// The collection's page in the media server's web app
	CollectionPageURL(ctx context.Context, collection models.CollectionItem) (string, logging.LogErrorInfo)

	// Refresh the metadata for a specific media item
	RefreshMediaItemMetadata(ctx context.Context, item *models.MediaItem, refreshRatingKey string, updateImage bool) (Err logging.LogErrorInfo)

	// Handle Labels (Plex Exclusive)
	AddLabelToMediaItem(ctx context.Context, item models.MediaItem, selectedTypes models.SelectedTypes, applied []models.ImageFile) (Err logging.LogErrorInfo)

	// Rate a specific media item (Plex and Silo)
	RateMediaItem(ctx context.Context, item *models.MediaItem, rating float64) (Err logging.LogErrorInfo)

	///////////////////////////////////////////////////////////////////////////////////////////////////////////////////

	// Download an image for a specific Media Item
	DownloadApplyImageToMediaItem(ctx context.Context, item *models.MediaItem, source *artwork.Image) (Err logging.LogErrorInfo)

	// Apply a collection image to a specific Collection Item
	ApplyCollectionImage(ctx context.Context, collectionItem *models.CollectionItem, source *artwork.Image) (Err logging.LogErrorInfo)

	// Create a collection in a movie library with the movies, tmdbID is the TMDB collection it's for, overview is its description
	CreateMovieCollection(ctx context.Context, library models.LibrarySection, title string, tmdbID string, overview string, items []models.MediaItem) (collection models.CollectionItem, Err logging.LogErrorInfo)

	// Set a collection's description
	SetCollectionSummary(ctx context.Context, collection models.CollectionItem, summary string) (Err logging.LogErrorInfo)

	// Add movies to a collection
	AddToMovieCollection(ctx context.Context, collection models.CollectionItem, items []models.MediaItem) (Err logging.LogErrorInfo)
}

func resolveMediaServerConfig(ms *config.Config_MediaServer) *config.Config_MediaServer {
	if ms == nil {
		return &config.Current.MediaServer
	}
	return ms
}

func NewMediaServerClient(mediaServerConfig *config.Config_MediaServer) (MediaServerInterface, logging.LogErrorInfo) {
	cfg := resolveMediaServerConfig(mediaServerConfig)

	switch cfg.Type {
	case "Plex":
		return &plex.Plex{Config: *cfg}, logging.LogErrorInfo{}
	case "Jellyfin", "Emby":
		return &ej.EJ{Config: *cfg}, logging.LogErrorInfo{}
	case "Silo":
		return &silo.Silo{Config: *cfg}, logging.LogErrorInfo{}
	case "Tofa":
		return &tofa.Tofa{Config: *cfg}, logging.LogErrorInfo{}
	default:
		return nil, logging.LogErrorInfo{
			Message: fmt.Sprintf("unsupported media server type: %s", cfg.Type),
		}
	}
}

func TestConnection(ctx context.Context, mediaServerConfig *config.Config_MediaServer) (connectionOk bool, serverName string, serverVersion string, Err logging.LogErrorInfo) {
	msClient, Err := NewMediaServerClient(mediaServerConfig)
	if Err.Message != "" {
		return false, "", "", Err
	}
	return msClient.TestConnection(ctx, *mediaServerConfig)
}

func GetAdminUser(ctx context.Context, mediaServerConfig *config.Config_MediaServer) (userID string, Err logging.LogErrorInfo) {
	msClient, Err := NewMediaServerClient(mediaServerConfig)
	if Err.Message != "" {
		return "", Err
	}
	return msClient.GetAdminUser(ctx, *mediaServerConfig)
}

///////////////////////////////////////////////////////////////////////////////////////////////////////////////////

func GetLibrarySections(ctx context.Context, mediaServerConfig *config.Config_MediaServer) (sections []models.LibrarySection, Err logging.LogErrorInfo) {
	msClient, Err := NewMediaServerClient(mediaServerConfig)
	if Err.Message != "" {
		return nil, Err
	}
	return msClient.GetLibrarySections(ctx, *mediaServerConfig)
}

func GetLibrarySectionDetails(ctx context.Context, library *models.LibrarySection) (found bool, Err logging.LogErrorInfo) {
	msClient, Err := NewMediaServerClient(&config.Current.MediaServer)
	if Err.Message != "" {
		return false, Err
	}
	return msClient.GetLibrarySectionDetails(ctx, library)
}

func GetMovieCollections(ctx context.Context, section models.LibrarySection) (collections []models.CollectionItem, Err logging.LogErrorInfo) {
	msClient, Err := NewMediaServerClient(&config.Current.MediaServer)
	if Err.Message != "" {
		return nil, Err
	}
	return msClient.GetMovieCollections(ctx, section)
}

///////////////////////////////////////////////////////////////////////////////////////////////////////////////////

func GetMediaItemImage(ctx context.Context, item *models.MediaItem, imageRatingKey string, imageType string) (imageData []byte, Err logging.LogErrorInfo) {
	msClient, Err := NewMediaServerClient(&config.Current.MediaServer)
	if Err.Message != "" {
		return nil, Err
	}
	return msClient.GetMediaItemImage(ctx, item, imageRatingKey, imageType)
}

func GetCollectionItemImage(ctx context.Context, item *models.CollectionItem, imageType string) (imageData []byte, Err logging.LogErrorInfo) {
	if server := config.Current.MediaServer.Type; !models.MediaServerTakesImage(server, "collection_"+imageType) {
		_, logAction := logging.AddSubActionToContext(ctx, fmt.Sprintf("Fetching %s for Collection '%s'", imageType, item.Title), logging.LevelDebug)
		defer logAction.Complete()
		logAction.SetError(fmt.Sprintf("%s collections don't have this image", server), "Use an image type the media server has",
			map[string]any{"image_type": imageType})
		return nil, *logAction.Error
	}
	msClient, Err := NewMediaServerClient(&config.Current.MediaServer)
	if Err.Message != "" {
		return nil, Err
	}
	return msClient.GetCollectionItemImage(ctx, item, imageType)
}

///////////////////////////////////////////////////////////////////////////////////////////////////////////////////

func GetCollectionChildrenItems(ctx context.Context, collection *models.CollectionItem) (Err logging.LogErrorInfo) {
	msClient, Err := NewMediaServerClient(&config.Current.MediaServer)
	if Err.Message != "" {
		return Err
	}
	return msClient.GetMovieCollectionChildrenItems(ctx, collection)
}

///////////////////////////////////////////////////////////////////////////////////////////////////////////////////

func GetMediaItemDetails(ctx context.Context, item *models.MediaItem) (found bool, Err logging.LogErrorInfo) {
	msClient, Err := NewMediaServerClient(&config.Current.MediaServer)
	if Err.Message != "" {
		return false, Err
	}
	return msClient.GetMediaItemDetails(ctx, item)
}

func RefreshMediaItemMetadata(ctx context.Context, item *models.MediaItem, refreshRatingKey string, updateImage bool) (Err logging.LogErrorInfo) {
	msClient, Err := NewMediaServerClient(&config.Current.MediaServer)
	if Err.Message != "" {
		return Err
	}
	return msClient.RefreshMediaItemMetadata(ctx, item, refreshRatingKey, updateImage)
}

// AddLabelToMediaItem adds labels on every Plex media server. applied is the images just applied, for the Overlay label.
func AddLabelToMediaItem(ctx context.Context, item models.MediaItem, selectedTypes models.SelectedTypes, applied []models.ImageFile) (Err logging.LogErrorInfo) {
	if len(config.Current.LabelsAndTags.Applications) == 0 {
		return logging.LogErrorInfo{}
	}
	if Err := AddLabelToMainMediaServer(ctx, item, selectedTypes, applied); Err.Message != "" {
		return Err
	}

	for _, mainItem := range itemInEveryLibrary(item) {
		applyToOtherMediaServers(ctx, mainItem, "labels", isPlex, func(ctx context.Context, _ config.Config_MediaServer, msClient MediaServerInterface, otherItem *models.MediaItem) logging.LogErrorInfo {
			return msClient.AddLabelToMediaItem(ctx, *otherItem, selectedTypes, applied)
		})
	}
	return logging.LogErrorInfo{}
}

// AddLabelToMainMediaServer is AddLabelToMediaItem on the main media server only
func AddLabelToMainMediaServer(ctx context.Context, item models.MediaItem, selectedTypes models.SelectedTypes, applied []models.ImageFile) (Err logging.LogErrorInfo) {
	if len(config.Current.LabelsAndTags.Applications) == 0 || config.Current.MediaServer.Type != "Plex" {
		return logging.LogErrorInfo{}
	}
	msClient, Err := NewMediaServerClient(&config.Current.MediaServer)
	if Err.Message != "" {
		return Err
	}
	return msClient.AddLabelToMediaItem(ctx, item, selectedTypes, applied)
}

// RateMediaItem rates the item on every Plex and Silo media server
func RateMediaItem(ctx context.Context, item *models.MediaItem, rating float64) (Err logging.LogErrorInfo) {
	if supportsRating(config.Current.MediaServer) {
		msClient, Err := NewMediaServerClient(&config.Current.MediaServer)
		if Err.Message != "" {
			return Err
		}
		Err = msClient.RateMediaItem(ctx, item, rating)
		if Err.Message != "" {
			return Err
		}
	}

	applyToOtherMediaServers(ctx, *item, "the rating", supportsRating, func(ctx context.Context, _ config.Config_MediaServer, msClient MediaServerInterface, otherItem *models.MediaItem) logging.LogErrorInfo {
		return msClient.RateMediaItem(ctx, otherItem, rating)
	})
	return logging.LogErrorInfo{}
}

func isPlex(server config.Config_MediaServer) bool {
	return server.Type == "Plex"
}

func supportsRating(server config.Config_MediaServer) bool {
	return server.Type == "Plex" || server.Type == "Silo"
}

///////////////////////////////////////////////////////////////////////////////////////////////////////////////////

// DownloadApplyImageToMediaItem applies an image on every media server, once a download slot is free
func DownloadApplyImageToMediaItem(ctx context.Context, item *models.MediaItem, imageFile models.ImageFile) (Err logging.LogErrorInfo) {
	ctx, applied := withAppliedImages(ctx)
	Err = withDownloadSlot(ctx, func() logging.LogErrorInfo {
		return downloadApplyImageToMediaItem(ctx, item, imageFile)
	})
	applied.save(ctx)
	return Err
}

func downloadApplyImageToMediaItem(ctx context.Context, item *models.MediaItem, imageFile models.ImageFile) (Err logging.LogErrorInfo) {
	source := itemArtwork(item, imageFile)
	Err = applyMainImage(ctx, item, source)
	if Err.Message != "" {
		return Err
	}
	// With Apply Images off, the image is only saved next to your media
	if !config.AppliesImages() {
		return logging.LogErrorInfo{}
	}

	// Another media server can also have one item for every library
	var mu sync.Mutex
	done := map[string]bool{}
	mainItems := itemInEveryLibrary(*item)
	atTheSameTime(ctx, len(mainItems), func(i int) {
		mainItem := mainItems[i]
		applyToOtherMediaServers(ctx, mainItem, fmt.Sprintf("the %s image", imageFile.Type), nil, func(ctx context.Context, server config.Config_MediaServer, msClient MediaServerInterface, otherItem *models.MediaItem) logging.LogErrorInfo {
			if ratingKey, _ := imagePlace(*otherItem, imageFile); i > 0 && ratingKey == "" {
				logging.Event(ctx, logging.LevelDebug, "This library doesn't have the season or episode", nil)
				return logging.LogErrorInfo{}
			}
			key := server.ID + "|" + otherItem.RatingKey
			mu.Lock()
			applied := done[key]
			done[key] = true
			mu.Unlock()
			if applied {
				return logging.LogErrorInfo{}
			}
			Err := msClient.DownloadApplyImageToMediaItem(ctx, otherItem, source)
			if Err.Message == "" {
				addAppliedImage(ctx, server, mainItem, *otherItem, source)
			}
			return Err
		})
	})
	// Ordinary secondary server errors are warnings. A conversion failure needs
	// to reach Download History so the user can retry the image.
	return source.ConversionError
}

// BeforeApplyImage runs before each image is applied, set by the test sandbox in dev builds
var BeforeApplyImage func(ctx context.Context, item models.MediaItem, image models.ImageFile) logging.LogErrorInfo

// DownloadApplyImageToMainMediaServer applies an image on the main media server only
func DownloadApplyImageToMainMediaServer(ctx context.Context, item *models.MediaItem, imageFile models.ImageFile) (Err logging.LogErrorInfo) {
	return applyMainImage(ctx, item, itemArtwork(item, imageFile))
}

func itemArtwork(item *models.MediaItem, file models.ImageFile) *artwork.Image {
	source := artwork.New(file)
	source.Label = utils.ImageLabel(item.Title, item.Year, item.LibraryTitle, file)
	source.Fetch = getImageForSave
	return source
}

func applyMainImage(ctx context.Context, item *models.MediaItem, source *artwork.Image) logging.LogErrorInfo {
	imageFile := source.File
	if BeforeApplyImage != nil {
		if Err := BeforeApplyImage(ctx, *item, imageFile); Err.Message != "" {
			return Err
		}
	}
	msClient, Err := newMainMediaServerClient(&config.Current.MediaServer)
	if Err.Message != "" {
		return Err
	}
	if config.Current.Images.SaveImagesLocally.Enabled {
		data, contentType, err := source.Bytes(ctx, localImageServers(*item, imageFile.Type)...)
		if err.Message != "" {
			return err
		}
		if err := saveImageLocally(ctx, item, imageFile, data, contentType, msClient.GetMediaItemDetails); err.Message != "" {
			return err
		}
		if !config.AppliesImages() {
			return logging.LogErrorInfo{}
		}
	}
	if !models.MediaServerTakesImage(config.Current.MediaServer.Type, imageFile.Type) {
		logging.Event(ctx, logging.LevelDebug, utils.NotTakenOutcome(config.Current.MediaServer.Type, imageFile, config.Current.Images.SaveImagesLocally.Enabled), nil)
		return logging.LogErrorInfo{}
	}
	Err = msClient.DownloadApplyImageToMediaItem(ctx, item, source)
	if Err.Message == "" {
		addAppliedImage(ctx, config.Current.MediaServer, *item, *item, source)
	}
	return Err
}

// Only count servers that have the item in a mapped library and take this
// artwork slot. A disabled or unrelated server must not force a conversion.
func localImageServers(item models.MediaItem, slot string) []string {
	var servers []string
	if models.MediaServerTakesImage(config.Current.MediaServer.Type, slot) {
		servers = append(servers, config.Current.MediaServer.Type)
	}
	for _, server := range otherMediaServers(nil) {
		if !models.MediaServerTakesImage(server.Type, slot) {
			continue
		}
		if _, _, ok := findInLibraryStore(cache.ServerLibraryStore(server.ID), mappedLibraries(server, item.LibraryTitle), item); ok {
			servers = append(servers, server.Type)
		}
	}
	return servers
}

// Set in tests
var (
	newMainMediaServerClient = NewMediaServerClient
	getImageForSave          = mediux.FetchImage
	saveImageLocally         = localimage.SaveImageLocally
)

// SetCollectionSummary sets a collection's description on the main media server
func SetCollectionSummary(ctx context.Context, collection models.CollectionItem, summary string) logging.LogErrorInfo {
	msClient, Err := NewMediaServerClient(&config.Current.MediaServer)
	if Err.Message != "" {
		return Err
	}
	return msClient.SetCollectionSummary(ctx, collection, summary)
}

// CreateMovieCollection creates a collection on the main media server, tmdbID is the TMDB collection it's for, overview is its description
func CreateMovieCollection(ctx context.Context, library models.LibrarySection, title string, tmdbID string, overview string, items []models.MediaItem) (models.CollectionItem, logging.LogErrorInfo) {
	msClient, Err := NewMediaServerClient(&config.Current.MediaServer)
	if Err.Message != "" {
		return models.CollectionItem{}, Err
	}
	return msClient.CreateMovieCollection(ctx, library, title, tmdbID, overview, items)
}

// AddToMovieCollection adds movies to a collection on the main media server
func AddToMovieCollection(ctx context.Context, collection models.CollectionItem, items []models.MediaItem) logging.LogErrorInfo {
	msClient, Err := NewMediaServerClient(&config.Current.MediaServer)
	if Err.Message != "" {
		return Err
	}
	return msClient.AddToMovieCollection(ctx, collection, items)
}

// ApplyCollectionImage applies a collection image on the main media server, once a download slot is free.
// With a Save Images Locally Path, it's saved there first.
func ApplyCollectionImage(ctx context.Context, collectionItem *models.CollectionItem, imageFile models.ImageFile) (Err logging.LogErrorInfo) {
	return withDownloadSlot(ctx, func() logging.LogErrorInfo {
		msClient, Err := NewMediaServerClient(&config.Current.MediaServer)
		if Err.Message != "" {
			return Err
		}
		_, Err = saveApplyCollectionImage(ctx, msClient, collectionItem, imageFile)
		return Err
	})
}

// Set in tests
var saveCollectionImageLocally = localimage.SaveCollectionImageLocally

// saveApplyCollectionImage saves a collection image in the Save Images Locally Path when it's set, then applies it.
// With Apply Images off, a saved image isn't applied. Without a Path, it's always applied, as it can't be saved anywhere.
func saveApplyCollectionImage(ctx context.Context, msClient MediaServerInterface, collection *models.CollectionItem, imageFile models.ImageFile) (savedOnly bool, Err logging.LogErrorInfo) {
	source := artwork.New(imageFile)
	source.Label = utils.ImageLabel(collection.Title, 0, collection.LibraryTitle, imageFile)
	source.Fetch = getImageForSave
	if localimage.SavesCollectionImages() {
		var servers []string
		if models.MediaServerTakesImage(config.Current.MediaServer.Type, imageFile.Type) {
			servers = append(servers, config.Current.MediaServer.Type)
		}
		imageData, imageType, Err := source.Bytes(ctx, servers...)
		if Err.Message != "" {
			return false, Err
		}
		if Err := saveCollectionImageLocally(ctx, *collection, imageFile, imageData, imageType); Err.Message != "" {
			return false, Err
		}
		if !config.AppliesImages() {
			return true, logging.LogErrorInfo{}
		}
	}
	return false, msClient.ApplyCollectionImage(ctx, collection, source)
}
