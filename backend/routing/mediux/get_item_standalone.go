package routes_mediux

import (
	"aura/cache"
	"aura/database"
	"aura/logging"
	"aura/mediux"
	"aura/models"
	"aura/utils/httpx"
	"net/http"
)

type getItemStandaloneResponse struct {
	Assets        []models.StandaloneAsset `json:"assets"`         // MediUX's standalone images for the item, newest first in each spot
	Saved         []models.SavedAsset      `json:"saved"`          // The item's saved standalone images
	SetImages     []models.SavedSetImage   `json:"set_images"`     // The spots the item's saved sets have an image for
	Incomplete    bool                     `json:"incomplete"`     // Some season images couldn't be loaded and aren't in assets
	FailedSeasons []int                    `json:"failed_seasons"` // The seasons that couldn't be loaded, empty with incomplete when it's all of them
}

// GetItemStandaloneAssets godoc
// @Summary      Get Mediux Item Standalone Images
// @Description  The images MediUX has for a movie or show that aren't in a set, with the ones saved for the item. Each standalone image is saved for its own spot, like season 2's poster, and sets don't replace it during Auto Download. set_images is the spots the item's saved sets have an image for. When some of a show's seasons can't be loaded, incomplete is true and the other images are still returned.
// @Tags         Mediux
// @Produce      json
// @Param        tmdb_id query string true "TMDB ID of the media item"
// @Param        item_type query string true "Type of the media item (movie or show)"
// @Param        item_library_title query string true "Title of the library the media item belongs to"
// @Param        edition query string false "Edition of the media item, empty for the standard edition"
// @Security     SessionCookie
// @Security     ApiKeyAuth
// @Failure      401  {object}  httpx.UnauthorizedResponse "Unauthorized (only when Auth.Enabled=true)"
// @Success      200  {object}  httpx.JSONResponse{data=getItemStandaloneResponse}
// @Failure      500  {object}  httpx.JSONResponse "Internal Server Error"
// @Router       /api/mediux/standalone/item [get]
func GetItemStandaloneAssets(w http.ResponseWriter, r *http.Request) {
	ctx, ld := logging.CreateLoggingContext(r.Context(), r.URL.Path)
	logAction := ld.AddAction("Get Mediux Item Standalone Images", logging.LevelInfo)
	ctx = logging.WithCurrentAction(ctx, logAction)
	response := getItemStandaloneResponse{Assets: []models.StandaloneAsset{}, Saved: []models.SavedAsset{}, SetImages: []models.SavedSetImage{}, FailedSeasons: []int{}}

	query := r.URL.Query()
	tmdbID, itemType, libraryTitle, edition := query.Get("tmdb_id"), query.Get("item_type"), query.Get("item_library_title"), query.Get("edition")
	if tmdbID == "" || libraryTitle == "" || (itemType != "movie" && itemType != "show") {
		logAction.SetError("Missing Query Parameters", "tmdb_id, item_library_title and item_type (movie or show) are required",
			map[string]any{"tmdb_id": tmdbID, "item_type": itemType, "item_library_title": libraryTitle})
		httpx.SendResponse(w, ld, response)
		return
	}

	// Only the seasons the item has on the media server, when it's known
	var seasons map[int]bool
	if item, found := cache.LibraryStore.GetMediaItemFromSectionByTMDBIDAndEdition(libraryTitle, tmdbID, edition); found && item != nil && item.Series != nil && len(item.Series.Seasons) > 0 {
		seasons = map[int]bool{}
		for _, season := range item.Series.Seasons {
			seasons[season.SeasonNumber] = true
		}
	}

	assets, missing, Err := mediux.GetAvailableStandaloneAssets(ctx, itemType, tmdbID, seasons)
	if Err.Message != "" {
		logAction.SetErrorFromInfo(Err)
		httpx.SendResponse(w, ld, response)
		return
	}
	response.Assets = assets
	if missing.Err.Message != "" {
		response.Incomplete = true
		response.FailedSeasons = append(response.FailedSeasons, missing.Seasons...)
		logAction.AppendWarning("season_images", "Failed to get some season images: "+missing.Err.Message)
	}

	saved, Err := database.ListSavedAssets(ctx, database.SavedAssetsFilter{TMDB_ID: tmdbID, LibraryTitle: libraryTitle, Edition: &edition})
	if Err.Message != "" {
		logAction.SetErrorFromInfo(Err)
		httpx.SendResponse(w, ld, response)
		return
	}
	response.Saved = saved
	setImages, Err := database.ListSavedSetImages(ctx, tmdbID, libraryTitle, edition)
	if Err.Message != "" {
		logAction.SetErrorFromInfo(Err)
		httpx.SendResponse(w, ld, response)
		return
	}
	response.SetImages = setImages
	logAction.AppendResult("standalone_images", len(assets))
	logAction.AppendResult("saved", len(saved))
	httpx.SendResponse(w, ld, response)
}
