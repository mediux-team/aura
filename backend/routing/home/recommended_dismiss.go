package routes_home

import (
	"aura/database"
	"aura/home"
	"aura/logging"
	"aura/utils/httpx"
	"context"
	"net/http"
)

// RecommendedSetDismissal_Request is a recommended set to dismiss or restore
type RecommendedSetDismissal_Request struct {
	TMDB_ID      string `json:"tmdb_id"`
	LibraryTitle string `json:"library_title"`
	Edition      string `json:"edition"`
	SetID        string `json:"set_id"`
	How          string `json:"how" enums:"set,until_updated,item"` // set, until_updated or item
}

// DismissRecommendedSet godoc
// @Summary      Dismiss a Recommended Set
// @Description  Hide a recommended set. set hides it for good, until_updated hides it until its creator updates it on MediUX, and item hides every recommended set of the item, now and later. Auto Download, notifications and downloading sets aren't changed.
// @Tags         Dashboard
// @Accept       json
// @Produce      json
// @Param        req  body  RecommendedSetDismissal_Request  true  "The set and how to dismiss it"
// @Security     SessionCookie
// @Security     ApiKeyAuth
// @Failure      401  {object}  httpx.UnauthorizedResponse "Unauthorized (only when Auth.Enabled=true)"
// @Success      200  {object}  httpx.JSONResponse
// @Failure      500  {object}  httpx.JSONResponse "Internal Server Error"
// @Router       /api/home/recommended-sets/dismiss [post]
func DismissRecommendedSet(w http.ResponseWriter, r *http.Request) {
	changeDismissal(w, r, "Dismiss a Recommended Set", home.DismissRecommendedSet)
}

// RestoreRecommendedSet godoc
// @Summary      Restore a Recommended Set
// @Description  Use the set's dismissed value for how. The item option resumes recommendations for that item. Individually dismissed sets stay hidden.
// @Tags         Dashboard
// @Accept       json
// @Produce      json
// @Param        req  body  RecommendedSetDismissal_Request  true  "The set and how it was dismissed"
// @Security     SessionCookie
// @Security     ApiKeyAuth
// @Failure      401  {object}  httpx.UnauthorizedResponse "Unauthorized (only when Auth.Enabled=true)"
// @Success      200  {object}  httpx.JSONResponse
// @Failure      500  {object}  httpx.JSONResponse "Internal Server Error"
// @Router       /api/home/recommended-sets/restore [post]
func RestoreRecommendedSet(w http.ResponseWriter, r *http.Request) {
	changeDismissal(w, r, "Restore a Recommended Set", home.RestoreRecommendedSet)
}

func changeDismissal(w http.ResponseWriter, r *http.Request, name string, change func(ctx context.Context, item database.ItemKey, setID, how string) logging.LogErrorInfo) {
	ctx, ld := logging.CreateLoggingContext(r.Context(), r.URL.Path)
	logAction := ld.AddAction(name, logging.LevelInfo)
	ctx = logging.WithCurrentAction(ctx, logAction)

	var req RecommendedSetDismissal_Request
	if Err := httpx.DecodeRequestBodyToJSON(ctx, r.Body, &req, name+" - Decode Request Body"); Err.Message != "" {
		httpx.SendResponse(w, ld, nil)
		return
	}
	if req.TMDB_ID == "" || req.LibraryTitle == "" || (req.SetID == "" && req.How != home.DismissItem) {
		logAction.SetError("Invalid request", "Send the item's tmdb_id and library_title, and the set_id", map[string]any{"request": req})
		httpx.SendResponse(w, ld, nil)
		return
	}
	item := database.ItemKey{TMDB_ID: req.TMDB_ID, LibraryTitle: req.LibraryTitle, Edition: req.Edition}
	if Err := change(ctx, item, req.SetID, req.How); Err.Message != "" {
		logAction.SetErrorFromInfo(Err)
		httpx.SendResponse(w, ld, nil)
		return
	}
	logAction.SetOutcomef("%s set %s of %s (%s)", req.How, req.SetID, req.TMDB_ID, req.LibraryTitle)
	httpx.SendResponse(w, ld, map[string]string{"result": "done"})
}
