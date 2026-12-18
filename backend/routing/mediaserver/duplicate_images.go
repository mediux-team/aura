package routes_ms

import (
	"aura/logging"
	"aura/mediaserver/localimage"
	"aura/tasks"
	"aura/utils/httpx"
	"net/http"
)

type duplicateImagesTaskResponse struct {
	Task tasks.Task `json:"task"` // Follow it with the app's events stream
}

type removeDuplicateImagesRequest struct {
	Paths []string `json:"paths"` // Paths from the last scan
}

// GetDuplicateImages godoc
// @Summary      Get Duplicate Images
// @Description  The duplicate images the last scan found: images aura saved next to your media, or to the Path in Settings > Images, that a newer one replaced. older_copy is a copy with the same name and another file type, like poster.jpg after a new poster.png. old_titlecard is a titlecard named from an episode file that was replaced by one with another name. Only files that end with aura's tag are listed, never your own. scan is the scan running now. They're kept until the next scan or a restart.
// @Tags         MediaServer
// @Produce      json
// @Security     SessionCookie
// @Security     ApiKeyAuth
// @Failure      401  {object}  httpx.UnauthorizedResponse "Unauthorized (only when Auth.Enabled=true)"
// @Success      200  {object}  httpx.JSONResponse{data=localimage.DuplicateImages}
// @Failure      500  {object}  httpx.JSONResponse "Internal Server Error"
// @Router       /api/mediaserver/images/duplicates [get]
func GetDuplicateImages(w http.ResponseWriter, r *http.Request) {
	_, ld := logging.CreateLoggingContext(r.Context(), r.URL.Path)
	ld.AddAction("Get Duplicate Images", logging.LevelDebug).Complete()
	httpx.SendResponse(w, ld, localimage.GetDuplicates())
}

// ScanDuplicateImages godoc
// @Summary      Scan for Duplicate Images
// @Description  Look for duplicate images as a background task: through the Path in Settings > Images when it's set, else the main media server's library folders. Only image files are opened, and only their last bytes are read. When a scan is running, that one is returned. Get the duplicates with GET /api/mediaserver/images/duplicates once it's done. The task's result is { folders_scanned, duplicates, size }.
// @Tags         MediaServer
// @Produce      json
// @Security     SessionCookie
// @Security     ApiKeyAuth
// @Failure      401  {object}  httpx.UnauthorizedResponse "Unauthorized (only when Auth.Enabled=true)"
// @Success      200  {object}  httpx.JSONResponse{data=duplicateImagesTaskResponse}
// @Failure      500  {object}  httpx.JSONResponse "Internal Server Error"
// @Router       /api/mediaserver/images/duplicates/scan [post]
func ScanDuplicateImages(w http.ResponseWriter, r *http.Request) {
	_, ld := logging.CreateLoggingContext(r.Context(), r.URL.Path)
	ld.AddAction("Scan for Duplicate Images", logging.LevelInfo).Complete()
	httpx.SendResponse(w, ld, duplicateImagesTaskResponse{Task: localimage.StartDuplicateScan()})
}

// CancelDuplicateImagesScan godoc
// @Summary      Cancel the Duplicate Images Scan
// @Description  Stop the running scan. The last scan's duplicates are kept. The task ends with cancelled true. task is empty when no scan is running.
// @Tags         MediaServer
// @Produce      json
// @Security     SessionCookie
// @Security     ApiKeyAuth
// @Failure      401  {object}  httpx.UnauthorizedResponse "Unauthorized (only when Auth.Enabled=true)"
// @Success      200  {object}  httpx.JSONResponse{data=duplicateImagesTaskResponse}
// @Failure      500  {object}  httpx.JSONResponse "Internal Server Error"
// @Router       /api/mediaserver/images/duplicates/scan/cancel [post]
func CancelDuplicateImagesScan(w http.ResponseWriter, r *http.Request) {
	_, ld := logging.CreateLoggingContext(r.Context(), r.URL.Path)
	logAction := ld.AddAction("Cancel the Duplicate Images Scan", logging.LevelInfo)
	task, cancelled := localimage.CancelDuplicateScan()
	logAction.AppendResult("cancelled", cancelled)
	logAction.Complete()
	httpx.SendResponse(w, ld, duplicateImagesTaskResponse{Task: task})
}

// RemoveDuplicateImages godoc
// @Summary      Remove Duplicate Images
// @Description  Remove picked duplicates from the last scan. They can't be recovered. Each is checked again first: it must still end with aura's tag, and the newer image, or the episode file that replaced its titlecard's, must still be there. Paths that aren't in the last scan are skipped. It can't run while a scan is running.
// @Tags         MediaServer
// @Accept       json
// @Produce      json
// @Param        req  body      removeDuplicateImagesRequest  true  "The duplicates to remove"
// @Security     SessionCookie
// @Security     ApiKeyAuth
// @Failure      401  {object}  httpx.UnauthorizedResponse "Unauthorized (only when Auth.Enabled=true)"
// @Success      200  {object}  httpx.JSONResponse{data=localimage.RemoveDuplicatesResult}
// @Failure      500  {object}  httpx.JSONResponse "Internal Server Error"
// @Router       /api/mediaserver/images/duplicates/remove [post]
func RemoveDuplicateImages(w http.ResponseWriter, r *http.Request) {
	ctx, ld := logging.CreateLoggingContext(r.Context(), r.URL.Path)
	logAction := ld.AddAction("Remove Duplicate Images", logging.LevelInfo)
	ctx = logging.WithCurrentAction(ctx, logAction)

	var req removeDuplicateImagesRequest
	if Err := httpx.DecodeRequestBodyToJSON(ctx, r.Body, &req, "Remove Duplicate Images - Decode Request Body"); Err.Message != "" {
		httpx.SendResponse(w, ld, nil)
		return
	}
	result, Err := localimage.RemoveDuplicates(ctx, req.Paths)
	if Err.Message != "" {
		logAction.SetErrorFromInfo(Err)
		httpx.SendResponse(w, ld, nil)
		return
	}
	logAction.AppendResult("removed", len(result.Removed))
	logAction.AppendResult("freed_bytes", result.Freed)
	if len(result.Skipped) > 0 {
		logAction.AppendResult("skipped", result.Skipped)
	}
	if len(result.Failed) > 0 {
		logAction.AppendWarning("failed", result.Failed)
	}
	logAction.Complete()
	httpx.SendResponse(w, ld, result)
}
