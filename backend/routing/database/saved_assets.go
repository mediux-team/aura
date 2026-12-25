package routes_db

import (
	"aura/cache"
	"aura/database"
	"aura/logging"
	"aura/models"
	"aura/savedsets"
	"aura/utils/httpx"
	"net/http"
	"strings"
)

// savedAssetResponse is a saved standalone image with the media servers it changed on
type savedAssetResponse struct {
	models.SavedAsset
	ChangedImages []models.ChangedImage `json:"changed_images,omitempty"`
}

type savedAssetsResponse struct {
	Assets []savedAssetResponse `json:"assets"`
}

// GetSavedAssets godoc
// @Summary      Get Saved Standalone Images
// @Description  Every saved standalone image, each for its own spot of an item, with the item on the media server when it's found. With tmdb_id and library_title, only that item's. changed_images has an entry for each media server that now shows a different image, found by the Check for Changed Images job.
// @Tags         Database
// @Produce      json
// @Param        tmdb_id query string false "Only this item's, by its TMDB ID"
// @Param        library_title query string false "Only this library's"
// @Param        edition query string false "Only this edition, with tmdb_id"
// @Param        changed_only query bool false "Only the images that changed on a media server"
// @Security     SessionCookie
// @Security     ApiKeyAuth
// @Failure      401  {object}  httpx.UnauthorizedResponse "Unauthorized (only when Auth.Enabled=true)"
// @Success      200  {object}  httpx.JSONResponse{data=savedAssetsResponse}
// @Failure      500  {object}  httpx.JSONResponse "Internal Server Error"
// @Router       /api/db/assets [get]
func GetSavedAssets(w http.ResponseWriter, r *http.Request) {
	ctx, ld := logging.CreateLoggingContext(r.Context(), r.URL.Path)
	logAction := ld.AddAction("Get Saved Standalone Images", logging.LevelDebug)
	ctx = logging.WithCurrentAction(ctx, logAction)
	response := savedAssetsResponse{Assets: []savedAssetResponse{}}

	query := r.URL.Query()
	filter := database.SavedAssetsFilter{TMDB_ID: query.Get("tmdb_id"), LibraryTitle: query.Get("library_title")}
	if filter.TMDB_ID != "" {
		edition := query.Get("edition")
		filter.Edition = &edition
	}
	saved, Err := database.ListSavedAssets(ctx, filter)
	if Err.Message != "" {
		logAction.SetErrorFromInfo(Err)
		httpx.SendResponse(w, ld, response)
		return
	}
	changedImages, Err := database.ListChangedImages(ctx)
	if Err.Message != "" {
		logAction.AppendWarning("changed_images", Err.Message)
	}
	changed := map[database.SavedItemKey][]models.ChangedImage{}
	for _, image := range changedImages {
		if image.Standalone {
			changed[image.Key()] = append(changed[image.Key()], image.ChangedImage)
		}
	}
	changedOnly := strings.ToLower(query.Get("changed_only")) == "true"
	for _, asset := range saved {
		if item, found := cache.LibraryStore.GetMediaItemFromSectionByTMDBIDAndEdition(asset.LibraryTitle, asset.TMDB_ID, asset.Edition); found && item != nil {
			asset.MediaItem = item
		}
		entry := savedAssetResponse{SavedAsset: asset}
		for _, image := range changed[database.SavedItemKey{TMDB_ID: asset.TMDB_ID, LibraryTitle: asset.LibraryTitle, Edition: asset.Edition}] {
			if image.Spot() == models.ImageSpot(asset.ImageFile) {
				entry.ChangedImages = append(entry.ChangedImages, image)
			}
		}
		if !changedOnly || len(entry.ChangedImages) > 0 {
			response.Assets = append(response.Assets, entry)
		}
	}
	httpx.SendResponse(w, ld, response)
}

// savedAssetsRequest is saved standalone images, by their row, and their Auto Download setting for a change
type savedAssetsRequest struct {
	RowIDs       []int64 `json:"row_ids"`
	AutoDownload bool    `json:"auto_download"`
}

func decodeSavedAssets(r *http.Request, logAction *logging.LogAction) (req savedAssetsRequest, ok bool) {
	ctx := logging.WithCurrentAction(r.Context(), logAction)
	if Err := httpx.DecodeRequestBodyToJSON(ctx, r.Body, &req, "Saved Standalone Images"); Err.Message != "" {
		return req, false
	}
	if len(req.RowIDs) == 0 {
		logAction.SetError("Missing the standalone images", "row_ids is required", nil)
		return req, false
	}
	return req, true
}

// UpdateSavedAssets godoc
// @Summary      Update Saved Standalone Images
// @Description  Turns Auto Download on or off for saved standalone images.
// @Tags         Database
// @Accept       json
// @Produce      json
// @Param        req body savedAssetsRequest true "The saved standalone images and their Auto Download setting"
// @Security     SessionCookie
// @Security     ApiKeyAuth
// @Failure      401  {object}  httpx.UnauthorizedResponse "Unauthorized (only when Auth.Enabled=true)"
// @Success      200  {object}  httpx.JSONResponse{data=savedAssetsRequest}
// @Failure      500  {object}  httpx.JSONResponse "Internal Server Error"
// @Router       /api/db/assets [patch]
func UpdateSavedAssets(w http.ResponseWriter, r *http.Request) {
	ctx, ld := logging.CreateLoggingContext(r.Context(), r.URL.Path)
	logAction := ld.AddAction("Update Saved Standalone Images", logging.LevelInfo)
	ctx = logging.WithCurrentAction(ctx, logAction)

	req, ok := decodeSavedAssets(r.WithContext(ctx), logAction)
	if !ok {
		httpx.SendResponse(w, ld, req)
		return
	}
	if Err := database.SetSavedAssetsAutoDownload(ctx, req.RowIDs, req.AutoDownload); Err.Message != "" {
		logAction.SetErrorFromInfo(Err)
	}
	httpx.SendResponse(w, ld, req)
}

// DeleteSavedAssets godoc
// @Summary      Delete Saved Standalone Images
// @Description  Removes saved standalone images from the database. The images stay on the media server, and the item's sets can use the spots again.
// @Tags         Database
// @Accept       json
// @Produce      json
// @Param        req body savedAssetsRequest true "The saved standalone images"
// @Security     SessionCookie
// @Security     ApiKeyAuth
// @Failure      401  {object}  httpx.UnauthorizedResponse "Unauthorized (only when Auth.Enabled=true)"
// @Success      200  {object}  httpx.JSONResponse{data=savedAssetsRequest}
// @Failure      500  {object}  httpx.JSONResponse "Internal Server Error"
// @Router       /api/db/assets/delete [post]
func DeleteSavedAssets(w http.ResponseWriter, r *http.Request) {
	ctx, ld := logging.CreateLoggingContext(r.Context(), r.URL.Path)
	logAction := ld.AddAction("Delete Saved Standalone Images", logging.LevelInfo)
	ctx = logging.WithCurrentAction(ctx, logAction)

	req, ok := decodeSavedAssets(r.WithContext(ctx), logAction)
	if !ok {
		httpx.SendResponse(w, ld, req)
		return
	}
	if Err := database.DeleteSavedAssets(ctx, req.RowIDs); Err.Message != "" {
		logAction.SetErrorFromInfo(Err)
	}
	logAction.AppendResult("deleted", len(req.RowIDs))
	httpx.SendResponse(w, ld, req)
}

type changedAssetsRequest struct {
	Action string  `json:"action"` // apply_again or keep_current
	RowIDs []int64 `json:"row_ids"`
}

// ChangedSavedAssets godoc
// @Summary      Apply Again or Keep Changed Standalone Images
// @Description  For saved standalone images that changed on a media server: apply_again adds them to the Download Queue, and keep_current keeps the images shown there now, so they no longer count as changed. Images that didn't change are skipped.
// @Tags         Database
// @Accept       json
// @Produce      json
// @Param        req body changedAssetsRequest true "The action and the saved standalone images"
// @Security     SessionCookie
// @Security     ApiKeyAuth
// @Failure      401  {object}  httpx.UnauthorizedResponse "Unauthorized (only when Auth.Enabled=true)"
// @Success      200  {object}  httpx.JSONResponse{data=savedsets.AssetsResult}
// @Failure      500  {object}  httpx.JSONResponse "Internal Server Error"
// @Router       /api/db/assets/changed [post]
func ChangedSavedAssets(w http.ResponseWriter, r *http.Request) {
	ctx, ld := logging.CreateLoggingContext(r.Context(), r.URL.Path)
	logAction := ld.AddAction("Changed Standalone Images", logging.LevelInfo)
	ctx = logging.WithCurrentAction(ctx, logAction)

	var req changedAssetsRequest
	var response savedsets.AssetsResult
	if Err := httpx.DecodeRequestBodyToJSON(ctx, r.Body, &req, "Changed Standalone Images - Decode Request Body"); Err.Message != "" {
		httpx.SendResponse(w, ld, response)
		return
	}
	if len(req.RowIDs) == 0 {
		logAction.SetError("Missing the standalone images", "row_ids is required", nil)
		httpx.SendResponse(w, ld, response)
		return
	}
	response, err := savedsets.ChangedAssets(ctx, req.Action, req.RowIDs)
	if err != nil {
		logAction.SetError("Could not change the standalone images", err.Error(), map[string]any{"action": req.Action, "images": len(req.RowIDs)})
	}
	logAction.AppendResult("done", response.Done)
	httpx.SendResponse(w, ld, response)
}
