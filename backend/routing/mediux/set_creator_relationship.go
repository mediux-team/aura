package routes_mediux

import (
	"aura/logging"
	"aura/mediux"
	"aura/utils/httpx"
	"net/http"
)

type setCreatorRelationshipRequest struct {
	Username     string `json:"username"`
	Relationship string `json:"relationship"` // follow, hide or none
}

// SetCreatorRelationship godoc
// @Summary      Follow or Hide a MediUX Creator
// @Description  Follows or hides a creator on the MediUX account aura is signed in to, or clears it with none. A creator is followed or hidden, not both. Needs can_manage_creators on the MediUX account, sign in again when it's false. MediUX allows 50 follow changes a day. Returns every creator you follow or hide.
// @Tags         Mediux
// @Accept       json
// @Produce      json
// @Param        req  body      setCreatorRelationshipRequest  true  "The creator, and follow, hide or none"
// @Security     SessionCookie
// @Security     ApiKeyAuth
// @Failure      401  {object}  httpx.UnauthorizedResponse "Unauthorized (only when Auth.Enabled=true)"
// @Success      200  {object}  httpx.JSONResponse{data=GetFollowedAndHiddenCreators_Response}
// @Failure      500  {object}  httpx.JSONResponse "Internal Server Error"
// @Router       /api/mediux/creators/follow-hide [post]
func SetCreatorRelationship(w http.ResponseWriter, r *http.Request) {
	ctx, ld := logging.CreateLoggingContext(r.Context(), r.URL.Path)
	logAction := ld.AddAction("Follow or Hide a MediUX Creator", logging.LevelInfo)
	ctx = logging.WithCurrentAction(ctx, logAction)

	var req setCreatorRelationshipRequest
	var response GetFollowedAndHiddenCreators_Response
	if Err := httpx.DecodeRequestBodyToJSON(ctx, r.Body, &req, "Follow or Hide - Decode Request Body"); Err.Message != "" {
		httpx.SendResponse(w, ld, response)
		return
	}
	creators, Err := mediux.SetCreatorRelationship(ctx, req.Username, req.Relationship)
	if Err.Message != "" {
		httpx.SendResponse(w, ld, response)
		return
	}
	response.Creators = creators
	httpx.SendResponse(w, ld, response)
}
