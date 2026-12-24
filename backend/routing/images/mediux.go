package routes_images

import (
	"aura/logging"
	"aura/mediux"
	"aura/models"
	"aura/utils"
	"aura/utils/httpx"
	"fmt"
	"net/http"
	"strconv"
)

// GetMediuxImage godoc
// @Summary      Get Mediux Image
// @Description  Get an image from Mediux by asset ID, modified date and quality
// @Tags         Images
// @Produce      image/jpeg,image/png,image/webp,image/avif,image/gif,image/svg+xml
// @Param        asset_id   query     string  true  "Asset ID of the image to fetch"
// @Param        modified_date   query     string  true  "Modified date of the image in ISO format (e.g. 2024-01-01T12:00:00Z)"
// @Param        quality   query     string  false  "Quality of the image to fetch (thumb, optimized, original). Default is thumb."
// @Param        type   query     string  false  "The image's type, like poster, for the logs"
// @Param        item_tmdb_id   query     string  false  "The TMDB ID of the image's item, for the logs"
// @Param        library_title   query     string  false  "The library of the image's item, for the logs"
// @Param        season_number   query     int  false  "The image's season, for the logs"
// @Param        episode_number   query     int  false  "The image's episode, for the logs"
// @Success      200  {string}  string "Image data in JPEG format"
// @Failure      500           {object}  httpx.JSONResponse "Internal Server Error"
// @Router       /api/images/mediux/item [get]
func GetMediuxImage(w http.ResponseWriter, r *http.Request) {
	ctx, ld := logging.CreateLoggingContext(r.Context(), r.URL.Path)
	logAction := ld.AddAction("Get Mediux Image", logging.LevelInfo)
	ctx = logging.WithCurrentAction(ctx, logAction)

	assetID := r.URL.Query().Get("asset_id")
	modifiedDate := r.URL.Query().Get("modified_date")
	quality := r.URL.Query().Get("quality") // thumb, optimized, original

	if quality == "" {
		quality = "thumb"
	}
	if quality != "thumb" && quality != "optimized" && quality != "original" {
		logAction.SetError("Invalid quality parameter", "quality must be one of: thumb, optimized, original", map[string]any{
			"quality": quality,
		})
		httpx.SendResponse(w, ld, nil)
		return
	}

	var imageQuality mediux.ImageQuality
	switch quality {
	case "thumb":
		imageQuality = mediux.ImageQualityThumb
	case "optimized":
		imageQuality = mediux.ImageQualityOptimized
	case "original":
		imageQuality = mediux.ImageQualityOriginal
	}

	// The item and image, for the cache log
	query := r.URL.Query()
	image := models.ImageFile{ID: assetID, Modified: utils.ConvertDateStringToTime(modifiedDate), Type: query.Get("type"),
		SeasonNumber: queryInt(query.Get("season_number")), EpisodeNumber: queryInt(query.Get("episode_number"))}
	itemLabel := mediux.ItemImageLabel(query.Get("item_tmdb_id"), "", query.Get("library_title"), image)
	imageData, imageType, Err := mediux.GetImage(ctx, image, imageQuality, itemLabel)
	if Err.Message != "" {
		httpx.SendResponse(w, ld, nil)
		return
	} else if len(imageData) == 0 {
		logAction.SetError("Image not found", "No image found for the provided asset ID and modified date",
			map[string]any{
				"asset_id":      assetID,
				"modified_date": modifiedDate,
				"quality":       quality,
			})
		httpx.SendResponse(w, ld, nil)
		return
	}

	if imageType == "image/svg+xml" {
		w.Header().Set("Content-Security-Policy", "sandbox; default-src 'none'; style-src 'unsafe-inline'; img-src data:")
	}
	w.Header().Set("Content-Type", imageType)
	w.WriteHeader(http.StatusOK)
	w.Write(imageData)
}

// GetMediuxAvatarImage godoc
// @Summary      Get Mediux Avatar Image
// @Description  Get a creator avatar image from MediUX by avatar ID or username
// @Tags         Images
// @Produce      image/jpeg
// @Param        avatar_id   query     string  false  "Avatar ID of the creator to fetch the avatar for"
// @Param        username    query     string  false  "Username of the creator to fetch the avatar for. With avatar_id, it's used to find the creator's new avatar when MediUX no longer has that one."
// @Success      200  {string}  string "Avatar image data in JPEG format"
// @Failure      404  {string}  string "The creator has no avatar or isn't on MediUX"
// @Failure      500           {object}  httpx.JSONResponse "Internal Server Error"
// @Router       /api/images/mediux/avatar [get]
func GetMediuxAvatarImage(w http.ResponseWriter, r *http.Request) {
	ctx, ld := logging.CreateLoggingContext(r.Context(), r.URL.Path)
	logAction := ld.AddAction("Get Mediux Avatar Image", logging.LevelInfo)
	ctx = logging.WithCurrentAction(ctx, logAction)

	avatarID := r.URL.Query().Get("avatar_id")
	username := r.URL.Query().Get("username")

	if avatarID == "" && username == "" {
		logAction.SetError("Missing parameters", "Either avatar_id or username must be provided",
			map[string]any{
				"avatar_id": avatarID,
				"username":  username,
			})
		httpx.SendResponse(w, ld, nil)
		return
	} else if avatarID == "" {
		id, Err := mediux.CreatorAvatarID(ctx, username)
		if Err.Message != "" {
			logAction.SetErrorFromInfo(Err)
			httpx.SendResponse(w, ld, nil)
			return
		}
		if id == "" {
			// The creator has no avatar or isn't on MediUX, so the browser doesn't ask again for a day
			keepProfileImage(w)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		avatarID = id
	}

	imageData, imageType, Err := mediux.GetCachedAvatarImage(ctx, avatarID)
	// MediUX no longer has the avatar after the creator changes it, so their profile has the new one
	if mediux.ProfileImageGone(Err) && username != "" {
		newID, rereadErr := mediux.RereadCreatorAvatarID(ctx, username)
		switch {
		case rereadErr.Message != "":
		case newID == "":
			// The creator removed their avatar
			keepProfileImage(w)
			w.WriteHeader(http.StatusNotFound)
			return
		case newID != avatarID:
			logAction.AppendResult("new_avatar_id", newID)
			imageData, imageType, Err = mediux.GetCachedAvatarImage(ctx, newID)
		}
	}
	if mediux.ProfileImageGone(Err) {
		// No new avatar was found, so it's asked for again next time
		w.WriteHeader(http.StatusNotFound)
		return
	} else if Err.Message != "" {
		logAction.SetErrorFromInfo(Err)
		httpx.SendResponse(w, ld, nil)
		return
	} else if len(imageData) == 0 {
		logAction.SetError("Avatar image not found", "No avatar image found for the provided avatar ID",
			map[string]any{
				"avatar_id": avatarID,
			})
		httpx.SendResponse(w, ld, nil)
		return
	}

	w.Header().Set("Content-Type", imageType)
	keepProfileImage(w)
	w.WriteHeader(http.StatusOK)
	w.Write(imageData)
}

// GetMediuxCreatorBackdropImage godoc
// @Summary      Get Mediux Creator Backdrop Image
// @Description  Get the backdrop a creator has on their MediUX profile. Many creators have none.
// @Tags         Images
// @Produce      image/avif
// @Param        username    query     string  true   "Username of the creator to fetch the backdrop for"
// @Param        size        query     string  false  "small is 300 pixels wide, large is up to 1920. Default is small."  Enums(small, large)
// @Success      200  {string}  string "Backdrop image data"
// @Failure      404  {string}  string "The creator has no backdrop or isn't on MediUX"
// @Failure      500           {object}  httpx.JSONResponse "Internal Server Error"
// @Router       /api/images/mediux/creator-backdrop [get]
func GetMediuxCreatorBackdropImage(w http.ResponseWriter, r *http.Request) {
	ctx, ld := logging.CreateLoggingContext(r.Context(), r.URL.Path)
	logAction := ld.AddAction("Get Mediux Creator Backdrop Image", logging.LevelInfo)
	ctx = logging.WithCurrentAction(ctx, logAction)

	username := r.URL.Query().Get("username")
	size := r.URL.Query().Get("size")
	if username == "" || (size != "" && size != "small" && size != "large") {
		logAction.SetError("Invalid parameters", "username must be provided, and size must be small or large",
			map[string]any{
				"username": username,
				"size":     size,
			})
		httpx.SendResponse(w, ld, nil)
		return
	}

	backdropID, Err := mediux.CreatorBackdropID(ctx, username)
	if Err.Message != "" {
		logAction.SetErrorFromInfo(Err)
		httpx.SendResponse(w, ld, nil)
		return
	}

	var imageData []byte
	var imageType string
	if backdropID != "" {
		imageData, imageType, Err = mediux.GetCachedCreatorBackdropImage(ctx, backdropID, size == "large")
		// MediUX no longer has the backdrop after the creator changes it, so their profile has the new one
		if mediux.ProfileImageGone(Err) {
			newID, rereadErr := mediux.RereadCreatorBackdropID(ctx, username)
			if rereadErr.Message == "" && newID != backdropID {
				backdropID = newID
				if newID != "" {
					imageData, imageType, Err = mediux.GetCachedCreatorBackdropImage(ctx, newID, size == "large")
				}
			}
		}
	}

	switch {
	case backdropID == "":
		// The creator has no backdrop or isn't on MediUX, so the browser doesn't ask again for a day
		keepProfileImage(w)
		w.WriteHeader(http.StatusNotFound)
		return
	case mediux.ProfileImageGone(Err):
		// No new backdrop was found, so it's asked for again next time
		w.WriteHeader(http.StatusNotFound)
		return
	case Err.Message != "":
		logAction.SetErrorFromInfo(Err)
		httpx.SendResponse(w, ld, nil)
		return
	}

	w.Header().Set("Content-Type", imageType)
	keepProfileImage(w)
	w.WriteHeader(http.StatusOK)
	w.Write(imageData)
}

// keepProfileImage has the browser keep a creator's avatar or backdrop for a day too, so pages show it without asking again
func keepProfileImage(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", fmt.Sprintf("private, max-age=%d", int(mediux.ProfileImageCacheDuration.Seconds())))
}

// queryInt is a query value as a number, nil when it isn't one
func queryInt(value string) *int {
	n, err := strconv.Atoi(value)
	if err != nil {
		return nil
	}
	return &n
}
