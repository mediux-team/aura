package routes_db

import (
	"aura/cache"
	"aura/database"
	"aura/logging"
	"aura/models"
	"aura/utils/httpx"
	"net/http"
)

type savedAssetsResponse struct {
	Assets []models.SavedAsset `json:"assets"`
}

// GetSavedAssets godoc
// @Summary      Get Saved Standalone Images
// @Description  Every saved standalone image, each for its own spot of an item, with the item on the media server when it's found. With tmdb_id and library_title, only that item's.
// @Tags         Database
// @Produce      json
// @Param        tmdb_id query string false "Only this item's, by its TMDB ID"
// @Param        library_title query string false "Only this library's"
// @Param        edition query string false "Only this edition, with tmdb_id"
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
	response := savedAssetsResponse{Assets: []models.SavedAsset{}}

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
	for i, asset := range saved {
		if item, found := cache.LibraryStore.GetMediaItemFromSectionByTMDBIDAndEdition(asset.LibraryTitle, asset.TMDB_ID, asset.Edition); found && item != nil {
			saved[i].MediaItem = item
		}
	}
	response.Assets = saved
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
