package mediaserver

import (
	"aura/cache"
	"aura/config"
	"aura/database"
	"aura/logging"
	"aura/mediaserver/artwork"
	"aura/models"
	"aura/utils"
	"context"
	"fmt"
	"slices"
	"sync"
	"time"
)

// imageIDReader is a media server that gives the IDs of the images it shows
type imageIDReader interface {
	// The image shown in the place of each image, by image spot. Images that couldn't be read are left out.
	GetImageIDs(ctx context.Context, item models.MediaItem, images []models.ImageFile) (ids map[string]models.ServerImage, Err logging.LogErrorInfo)
}

// Set in tests
var (
	saveAppliedImages   = database.SaveAppliedImages
	deleteAppliedImages = database.DeleteAppliedImages
)

// appliedImages is what was applied to an item on each media server, in each library
type appliedImages struct {
	mu      sync.Mutex
	servers []*serverAppliedImages
}

type serverAppliedImages struct {
	server   config.Config_MediaServer
	mainItem models.MediaItem // The main media server's item
	item     models.MediaItem // The item on this media server
	images   []models.ImageFile
	hashes   map[string]string // SHA-1 of the files uploaded, by image spot
}

type appliedImagesKey struct{}

// withAppliedImages keeps what is applied with the context, so save can get the images' IDs once
func withAppliedImages(ctx context.Context) (context.Context, *appliedImages) {
	applied := &appliedImages{}
	return context.WithValue(ctx, appliedImagesKey{}, applied), applied
}

// addAppliedImage adds an image that was applied to the item on the media server
func addAppliedImage(ctx context.Context, server config.Config_MediaServer, mainItem, item models.MediaItem, source *artwork.Image) {
	image := source.File
	applied, ok := ctx.Value(appliedImagesKey{}).(*appliedImages)
	if !ok || !models.MediaServerTakesImage(server.Type, image.Type) {
		return
	}
	// Emby, Jellyfin and Tofa keep the uploaded file as it is, Plex gives its own hash and Silo converts it
	hash := ""
	switch server.Type {
	case "Emby", "Jellyfin", "Tofa":
		hash = source.UploadedHash(server.Type)
	}

	applied.mu.Lock()
	defer applied.mu.Unlock()
	i := slices.IndexFunc(applied.servers, func(s *serverAppliedImages) bool {
		return s.server.ID == server.ID && s.mainItem.LibraryTitle == mainItem.LibraryTitle && s.mainItem.Edition == mainItem.Edition
	})
	if i < 0 {
		i = len(applied.servers)
		applied.servers = append(applied.servers, &serverAppliedImages{server: server, mainItem: mainItem, hashes: map[string]string{}})
	}
	s := applied.servers[i]
	s.item = item
	s.images = append(s.images, image)
	s.hashes[models.ImageSpot(image)] = hash
}

// save saves the IDs the media servers gave the applied images. An image without one is forgotten,
// as the ID saved before is for the image it replaced.
func (a *appliedImages) save(ctx context.Context) {
	atTheSameTime(ctx, len(a.servers), func(i int) {
		applied := a.servers[i]
		msClient, Err := newOtherMediaServerClient(&applied.server)
		if Err.Message != "" {
			return
		}
		if reader, ok := msClient.(imageIDReader); ok {
			applied.save(ctx, reader)
		}
	})
}

func (s *serverAppliedImages) save(ctx context.Context, reader imageIDReader) {
	ctx, logAction := logging.AddSubActionToContext(ctx, fmt.Sprintf("Saving the Image IDs of %s on %s", utils.MediaItemInText(s.mainItem), s.server.Name), logging.LevelDebug)
	defer logAction.Complete()
	// The images are applied, so a problem here is a warning
	logAction.FailuresAsWarnings()

	ids, Err := reader.GetImageIDs(ctx, s.item, s.images)
	if Err.Message != "" {
		logAction.AppendWarning("message", "Could not get the IDs of some images: "+Err.Message)
	}

	now := time.Now().Unix()
	found, missing := []database.AppliedImage{}, []database.AppliedImage{}
	for _, item := range s.sharedItems() {
		for _, image := range s.images {
			applied := database.AppliedImage{
				TMDB_ID: item.TMDB_ID, LibraryTitle: item.LibraryTitle, Edition: item.Edition,
				ImageType: image.Type, SeasonNumber: image.SeasonNumber, EpisodeNumber: image.EpisodeNumber,
				ServerID: s.server.ID, ImageID: image.ID, SavedAt: now, FromDownload: true,
			}
			id, ok := ids[models.ImageSpot(image)]
			if !ok {
				missing = append(missing, applied)
				continue
			}
			applied.ServerImageID, applied.PictureHash = id.ID, id.PictureHash
			if applied.PictureHash == "" {
				applied.PictureHash = s.hashes[models.ImageSpot(image)]
			}
			found = append(found, applied)
		}
	}
	if Err := saveAppliedImages(ctx, found); Err.Message != "" {
		logAction.AppendWarning("message", Err.Message)
		return
	}
	if Err := deleteAppliedImages(ctx, missing); Err.Message != "" {
		logAction.AppendWarning("message", Err.Message)
		return
	}
	logAction.SetOutcomef("%d of %d images", len(ids), len(s.images))
}

// sharedItems is the main media server's items that show the images: the item, and on Silo the same item in other libraries,
// as Silo has one item for all of them
func (s *serverAppliedImages) sharedItems() []models.MediaItem {
	items := []models.MediaItem{s.mainItem}
	if s.server.Type != "Silo" || s.item.RatingKey == "" {
		return items
	}
	isMain := s.server.ID == config.Current.MainMediaServer
	for _, other := range cache.LibraryStore.GetMediaItemsByTMDBID(s.mainItem.TMDB_ID) {
		if other.Type != s.mainItem.Type || (other.LibraryTitle == s.mainItem.LibraryTitle && other.Edition == s.mainItem.Edition) {
			continue
		}
		onServer, found := other, true
		if !isMain {
			onServer, _, found = findInLibraryStore(cache.ServerLibraryStore(s.server.ID), mappedLibraries(s.server, other.LibraryTitle), other)
		}
		if found && onServer.RatingKey == s.item.RatingKey {
			items = append(items, other)
		}
	}
	return items
}
