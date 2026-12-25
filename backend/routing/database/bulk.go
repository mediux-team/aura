package routes_db

import (
	"aura/database"
	"aura/logging"
	"aura/savedsets"
	"aura/tasks"
	"aura/utils/httpx"
	"net/http"
)

type bulkRequest struct {
	Action string           `json:"action"` // redownload, recheck, auto_download_on, auto_download_off, apply_labels_tags, notify_new_sets_on, notify_new_sets_off, apply_again, keep_current or delete
	Items  []savedsets.Item `json:"items"`
}

type bulkResponse struct {
	Task tasks.Task `json:"task"` // The action, follow it with the app's events stream. Its result is a savedsets.BulkResult.
}

// BulkEditSavedSets godoc
// @Summary      Bulk Edit Saved Sets
// @Description  Run a Bulk Edit action on saved items as one background task: redownload, recheck, auto_download_on, auto_download_off, apply_labels_tags, notify_new_sets_on, notify_new_sets_off, apply_again, keep_current or delete. apply_again adds only the images that changed on a media server to the Download Queue, and keep_current keeps the images shown there now. Items without changed images count as skipped. Follow it with GET /api/events.
// @Tags         Database
// @Accept       json
// @Produce      json
// @Param        req  body      bulkRequest  true  "The action and the saved items"
// @Security     SessionCookie
// @Security     ApiKeyAuth
// @Failure      401  {object}  httpx.UnauthorizedResponse "Unauthorized (only when Auth.Enabled=true)"
// @Success      200  {object}  httpx.JSONResponse{data=bulkResponse}
// @Failure      500  {object}  httpx.JSONResponse "Internal Server Error"
// @Router       /api/db/bulk [post]
func BulkEditSavedSets(w http.ResponseWriter, r *http.Request) {
	ctx, ld := logging.CreateLoggingContext(r.Context(), r.URL.Path)
	logAction := ld.AddAction("Bulk Edit Saved Sets", logging.LevelInfo)
	ctx = logging.WithCurrentAction(ctx, logAction)

	var req bulkRequest
	var response bulkResponse
	if Err := httpx.DecodeRequestBodyToJSON(ctx, r.Body, &req, "Bulk Edit - Decode Request Body"); Err.Message != "" {
		httpx.SendResponse(w, ld, response)
		return
	}
	task, err := savedsets.StartBulk(req.Action, req.Items)
	if err != nil {
		logAction.SetError("Could not start the Bulk Edit action", err.Error(), map[string]any{"action": req.Action, "items": len(req.Items)})
		httpx.SendResponse(w, ld, response)
		return
	}
	response.Task = task
	httpx.SendResponse(w, ld, response)
}

type collectionsBulkRequest struct {
	Action      string                        `json:"action"` // recheck, redownload, upgrade, auto_download_on or auto_download_off
	Collections []database.SavedCollectionKey `json:"collections"`
}

// BulkEditSavedCollections godoc
// @Summary      Bulk Edit Saved Collections
// @Description  Run a Bulk Edit action on saved collections as one background task: recheck, redownload, upgrade, auto_download_on, auto_download_off or update_overview (sets the description on the media server to the TMDB collection's overview from MediUX). The task's result is a savedsets.CollectionsBulkResult. Follow it with GET /api/events.
// @Tags         Database
// @Accept       json
// @Produce      json
// @Param        req  body      collectionsBulkRequest  true  "The action and the saved collections"
// @Security     SessionCookie
// @Security     ApiKeyAuth
// @Failure      401  {object}  httpx.UnauthorizedResponse "Unauthorized (only when Auth.Enabled=true)"
// @Success      200  {object}  httpx.JSONResponse{data=bulkResponse}
// @Failure      500  {object}  httpx.JSONResponse "Internal Server Error"
// @Router       /api/db/collections/bulk [post]
func BulkEditSavedCollections(w http.ResponseWriter, r *http.Request) {
	ctx, ld := logging.CreateLoggingContext(r.Context(), r.URL.Path)
	logAction := ld.AddAction("Bulk Edit Saved Collections", logging.LevelInfo)
	ctx = logging.WithCurrentAction(ctx, logAction)

	var req collectionsBulkRequest
	var response bulkResponse
	if Err := httpx.DecodeRequestBodyToJSON(ctx, r.Body, &req, "Bulk Edit - Decode Request Body"); Err.Message != "" {
		httpx.SendResponse(w, ld, response)
		return
	}
	task, err := savedsets.StartCollectionsBulk(req.Action, req.Collections)
	if err != nil {
		logAction.SetError("Could not start the Bulk Edit action", err.Error(), map[string]any{"action": req.Action, "collections": len(req.Collections)})
		httpx.SendResponse(w, ld, response)
		return
	}
	response.Task = task
	httpx.SendResponse(w, ld, response)
}

type itemsBulkRequest struct {
	Action string           `json:"action"` // ignore_always, ignore_until_new_set, stop_ignoring, notify_new_sets_on or notify_new_sets_off
	Items  []savedsets.Item `json:"items"`
}

// BulkEditMediaItems godoc
// @Summary      Bulk Edit Media Items
// @Description  Run a Bulk Edit action on the main media server's items as one background task: ignore_always, ignore_until_new_set, stop_ignoring, notify_new_sets_on or notify_new_sets_off. ignore_until_new_set ignores an item without sets or standalone images until one is available. Saved items aren't ignored, and only saved items are notified about, the others count as skipped. The task's result is a savedsets.ItemsBulkResult. Follow it with GET /api/events. Only one runs at a time.
// @Tags         Database
// @Accept       json
// @Produce      json
// @Param        req  body      itemsBulkRequest  true  "The action and the items"
// @Security     SessionCookie
// @Security     ApiKeyAuth
// @Failure      401  {object}  httpx.UnauthorizedResponse "Unauthorized (only when Auth.Enabled=true)"
// @Success      200  {object}  httpx.JSONResponse{data=bulkResponse}
// @Failure      500  {object}  httpx.JSONResponse "Internal Server Error"
// @Router       /api/db/items/bulk [post]
func BulkEditMediaItems(w http.ResponseWriter, r *http.Request) {
	ctx, ld := logging.CreateLoggingContext(r.Context(), r.URL.Path)
	logAction := ld.AddAction("Bulk Edit Media Items", logging.LevelInfo)
	ctx = logging.WithCurrentAction(ctx, logAction)

	var req itemsBulkRequest
	var response bulkResponse
	if Err := httpx.DecodeRequestBodyToJSON(ctx, r.Body, &req, "Bulk Edit - Decode Request Body"); Err.Message != "" {
		httpx.SendResponse(w, ld, response)
		return
	}
	task, err := savedsets.StartItemsBulk(req.Action, req.Items)
	if err != nil {
		logAction.SetError("Could not start the Bulk Edit action", err.Error(), map[string]any{"action": req.Action, "items": len(req.Items)})
		httpx.SendResponse(w, ld, response)
		return
	}
	response.Task = task
	httpx.SendResponse(w, ld, response)
}

// CancelBulkEditMediaItems godoc
// @Summary      Cancel Media Items Bulk Edit
// @Description  Stop the running Media Items Bulk Edit action. Items already done stay changed. The task ends with cancelled true. task is empty when none is running.
// @Tags         Database
// @Produce      json
// @Security     SessionCookie
// @Security     ApiKeyAuth
// @Failure      401  {object}  httpx.UnauthorizedResponse "Unauthorized (only when Auth.Enabled=true)"
// @Success      200  {object}  httpx.JSONResponse{data=bulkResponse}
// @Router       /api/db/items/bulk/cancel [post]
func CancelBulkEditMediaItems(w http.ResponseWriter, r *http.Request) {
	_, ld := logging.CreateLoggingContext(r.Context(), r.URL.Path)
	logAction := ld.AddAction("Cancel Media Items Bulk Edit", logging.LevelInfo)
	task, cancelled := savedsets.CancelItemsBulk()
	logAction.AppendResult("cancelled", cancelled)
	logAction.Complete()
	httpx.SendResponse(w, ld, bulkResponse{Task: task})
}
