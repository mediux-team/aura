package routes_images

import (
	"aura/cache"
	"aura/logging"
	"aura/mediaserver"
	"aura/models"
	"aura/utils/httpx"
	"net/http"
	"strconv"
)

// GetMediaItemImage godoc
// @Summary      Get Media Item Image
// @Description  Get a media item image (poster, backdrop, thumb or logo) from the media server by rating key and image type
// @Tags         Images
// @Produce      image/jpeg
// @Produce      image/png
// @Param        rating_key   query     string  true  "Rating Key of the media item"
// @Param        image_rating_key   query     string  false  "Rating Key of the specific image to fetch (if different from the media item rating key)"
// @Param        image_type   query     string  true  "Type of image to fetch (poster, backdrop, thumb, logo or square_art). Only Plex has square_art, and only Emby and Jellyfin have a movie or show's thumb."
// @Success      200  {string}  string "Image data, JPEG or PNG"
// @Failure      500           {object}  httpx.JSONResponse "Internal Server Error"
// @Router       /api/images/media/item [get]
func GetMediaItemImage(w http.ResponseWriter, r *http.Request) {
	ctx, ld := logging.CreateLoggingContext(r.Context(), r.URL.Path)
	logAction := ld.AddAction("Get Media Item Image From Media Server", logging.LevelInfo)
	ctx = logging.WithCurrentAction(ctx, logAction)

	ratingKey := r.URL.Query().Get("rating_key")
	imageRatingKey := r.URL.Query().Get("image_rating_key")
	imageType := r.URL.Query().Get("image_type")
	if ratingKey == "" || imageType == "" {
		logAction.SetError("Missing Query Parameters", "One or more required query parameters are missing",
			map[string]any{
				"rating_key":       ratingKey,
				"image_rating_key": imageRatingKey,
				"image_type":       imageType,
			})
		httpx.SendResponse(w, ld, nil)
		return
	} else if imageType != "poster" && imageType != "backdrop" && imageType != "thumb" && imageType != "logo" && imageType != "square_art" {
		logAction.SetError("Invalid Query Parameters", "Image type must be 'poster', 'backdrop', 'thumb', 'logo' or 'square_art'",
			map[string]any{
				"rating_key":       ratingKey,
				"image_rating_key": imageRatingKey,
				"image_type":       imageType,
			})
		httpx.SendResponse(w, ld, nil)
		return
	}

	// Get the matching media item from the cache
	item, found := cache.LibraryStore.GetMediaItemByRatingKey(ratingKey)
	if !found {
		if withoutTMDB, ok := cache.ItemsWithoutTMDBStore.GetByRatingKey(ratingKey); ok {
			item, found = &withoutTMDB, true
		}
	}
	if !found {
		logAction.SetError("Media Item Not Found", "No media item found matching the provided rating key",
			map[string]any{
				"rating_key": ratingKey,
			})
		httpx.SendResponse(w, ld, nil)
		return
	}

	// The item's own image uses its current key, as Silo can change it
	if imageRatingKey == "" || imageRatingKey == ratingKey {
		imageRatingKey = item.RatingKey
	}

	// If the image does not exist, then get it from the media server
	imageData, Err := mediaserver.GetMediaItemImage(ctx, item, imageRatingKey, imageType)
	if Err.Message != "" {
		httpx.SendResponse(w, ld, nil)
		return
	}

	// Logos are often PNG
	w.Header().Set("Content-Type", http.DetectContentType(imageData))
	// Write the image data to the response
	w.WriteHeader(http.StatusOK)
	w.Write(imageData)
}

// GetCollectionItemImage godoc
// @Summary      Get Collection Item Image
// @Description  Get a collection item image from the media server by rating key and image type
// @Tags         Images
// @Produce      image/jpeg
// @Produce      image/png
// @Param        rating_key   query     string  true  "Rating Key of the collection item"
// @Param        image_type   query     string  true  "Type of image to fetch (poster, backdrop, logo or square_art). Silo and Tofa have no logo, and only Plex has square_art."
// @Success      200  {string}  string "Image data, JPEG or PNG"
// @Failure      500           {object}  httpx.JSONResponse "Internal Server Error"
// @Router       /api/images/media/collection [get]
func GetCollectionItemImage(w http.ResponseWriter, r *http.Request) {
	ctx, ld := logging.CreateLoggingContext(r.Context(), r.URL.Path)
	logAction := ld.AddAction("Get Collection Item Image From Media Server", logging.LevelInfo)
	ctx = logging.WithCurrentAction(ctx, logAction)

	ratingKey := r.URL.Query().Get("rating_key")
	imageType := r.URL.Query().Get("image_type")
	if ratingKey == "" || imageType == "" {
		logAction.SetError("Missing Query Parameters", "One or more required query parameters are missing",
			map[string]any{
				"rating_key": ratingKey,
				"image_type": imageType,
			})
		httpx.SendResponse(w, ld, nil)
		return
	} else if imageType != "poster" && imageType != "backdrop" && imageType != "logo" && imageType != "square_art" {
		logAction.SetError("Invalid Query Parameters", "Image type must be 'poster', 'backdrop', 'logo' or 'square_art'",
			map[string]any{
				"rating_key": ratingKey,
				"image_type": imageType,
			})
		httpx.SendResponse(w, ld, nil)
		return
	}

	// Get the matching collection item from the cache
	item, found := cache.CollectionsStore.GetCollectionByRatingKey(ratingKey)
	if !found {
		logAction.SetError("Collection Item Not Found", "No collection item found matching the provided rating key in the cache",
			map[string]any{
				"rating_key": ratingKey,
			})
		httpx.SendResponse(w, ld, nil)
		return
	}

	imageData, Err := mediaserver.GetCollectionItemImage(ctx, item, imageType)
	if Err.Message != "" {
		httpx.SendResponse(w, ld, nil)
		return
	}

	// Logos are often PNG
	w.Header().Set("Content-Type", http.DetectContentType(imageData))
	// Write the image data to the response
	w.WriteHeader(http.StatusOK)
	w.Write(imageData)
}

// GetCurrentImage godoc
// @Summary      Get Current Image
// @Description  Get the image any of the media servers shows now in the place of a saved image, like one in changed_images. The item is found by its TMDB ID in the main media server's library.
// @Tags         Images
// @Produce      image/jpeg
// @Produce      image/png
// @Param        server_id   query     string  true  "The media server's ID"
// @Param        tmdb_id   query     string  true  "The item's TMDB ID"
// @Param        library_title   query     string  true  "The item's library on the main media server"
// @Param        edition   query     string  false  "The item's edition"
// @Param        image_type   query     string  true  "Type of image (poster, backdrop, logo, square_art, thumb, season_poster, season_backdrop or titlecard)"
// @Param        season_number   query     int  false  "The season, for a season image or titlecard"
// @Param        episode_number   query     int  false  "The episode, for a titlecard"
// @Success      200  {string}  string "Image data, JPEG or PNG"
// @Failure      500           {object}  httpx.JSONResponse "Internal Server Error"
// @Router       /api/images/media/current [get]
func GetCurrentImage(w http.ResponseWriter, r *http.Request) {
	ctx, ld := logging.CreateLoggingContext(r.Context(), r.URL.Path)
	logAction := ld.AddAction("Get Current Image From Media Server", logging.LevelInfo)
	ctx = logging.WithCurrentAction(ctx, logAction)

	query := r.URL.Query()
	number := func(name string) *int {
		if n, err := strconv.Atoi(query.Get(name)); err == nil {
			return &n
		}
		return nil
	}
	serverID, tmdbID, libraryTitle := query.Get("server_id"), query.Get("tmdb_id"), query.Get("library_title")
	image := models.ImageFile{Type: query.Get("image_type"), SeasonNumber: number("season_number"), EpisodeNumber: number("episode_number")}
	if serverID == "" || tmdbID == "" || libraryTitle == "" || !models.IsKnownImageType(image.Type) {
		logAction.SetError("Invalid Query Parameters", "server_id, tmdb_id, library_title and a known image_type are required",
			map[string]any{"server_id": serverID, "tmdb_id": tmdbID, "library_title": libraryTitle, "image_type": image.Type})
		httpx.SendResponse(w, ld, nil)
		return
	}

	imageData, Err := mediaserver.GetCurrentImage(ctx, serverID, tmdbID, libraryTitle, query.Get("edition"), image)
	if Err.Message != "" {
		logAction.SetErrorFromInfo(Err)
		httpx.SendResponse(w, ld, nil)
		return
	}

	// Logos are often PNG
	w.Header().Set("Content-Type", http.DetectContentType(imageData))
	w.WriteHeader(http.StatusOK)
	w.Write(imageData)
}
