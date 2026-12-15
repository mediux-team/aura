package routes_db

import (
	"aura/config"
	"aura/database"
	autodownload "aura/download/auto"
	"aura/logging"
	"aura/mediux"
	"aura/models"
	"aura/utils/httpx"
	"net/http"
	"slices"
)

type savedCollectionSetImagesResponse struct {
	Images      []models.ImageFile `json:"images"`       // The collection's own images in the set
	NotTaken    []string           `json:"not_taken"`    // The image types the main media server doesn't take, they can only be removed
	MediaServer string             `json:"media_server"` // The main media server's type, like Silo
}

// GetSavedCollectionSetImages godoc
// @Summary      Get a Collection Set's Images
// @Description  Gets the collection's own images in a MediUX collection set, for picking a saved collection's image types in Edit. not_taken lists the image types the main media server doesn't take, which can be removed but not added.
// @Tags         Database
// @Produce      json
// @Param        set_id query string true "The MediUX collection set ID"
// @Security     SessionCookie
// @Security     ApiKeyAuth
// @Failure      401  {object}  httpx.UnauthorizedResponse "Unauthorized (only when Auth.Enabled=true)"
// @Success      200  {object}  httpx.JSONResponse{data=savedCollectionSetImagesResponse}
// @Failure      500  {object}  httpx.JSONResponse "Internal Server Error"
// @Router       /api/db/collections/set-images [get]
func GetSavedCollectionSetImages(w http.ResponseWriter, r *http.Request) {
	ctx, ld := logging.CreateLoggingContext(r.Context(), r.URL.Path)
	logAction := ld.AddAction("Get Collection Set Images", logging.LevelDebug)
	ctx = logging.WithCurrentAction(ctx, logAction)
	response := savedCollectionSetImagesResponse{Images: []models.ImageFile{}, NotTaken: []string{}, MediaServer: config.Current.MediaServer.Type}

	setID := r.URL.Query().Get("set_id")
	if setID == "" {
		logAction.SetError("Missing the set ID", "set_id is required", nil)
		httpx.SendResponse(w, ld, response)
		return
	}
	set, Err := mediux.GetCollectionSetImages(ctx, setID)
	if Err.Message != "" {
		logAction.SetErrorFromInfo(Err)
		httpx.SendResponse(w, ld, response)
		return
	}
	response.Images = set.Images
	// Collections are only on the main media server
	for _, imageType := range models.CollectionImageTypes {
		if !models.MediaServerTakesImage(config.Current.MediaServer.Type, imageType) {
			response.NotTaken = append(response.NotTaken, imageType)
		}
	}
	httpx.SendResponse(w, ld, response)
}

type savedCollectionTypesRequest struct {
	database.SavedCollectionKey
	Types []database.SavedCollectionPick `json:"types"` // Every image type the collection keeps, with its set
}

type savedCollectionTypesResponse struct {
	Added   []string `json:"added"`             // The image types that are new, or from another set
	Queued  int      `json:"queued"`            // Download Queue jobs added for them
	Problem string   `json:"problem,omitempty"` // Why they weren't queued, Auto Download tries again
}

// UpdateSavedCollectionTypes godoc
// @Summary      Change a Saved Collection's Image Types
// @Description  Keeps only the picked image types of a saved collection, each from its set. The images of the types removed stay on the media server. The types added are downloaded in the Download Queue, and Auto Download tries again when they couldn't be. A type the main media server doesn't take can be kept from the set it's saved from, but not added.
// @Tags         Database
// @Accept       json
// @Produce      json
// @Param        req body savedCollectionTypesRequest true "The saved collection and its image types"
// @Security     SessionCookie
// @Security     ApiKeyAuth
// @Failure      401  {object}  httpx.UnauthorizedResponse "Unauthorized (only when Auth.Enabled=true)"
// @Success      200  {object}  httpx.JSONResponse{data=savedCollectionTypesResponse}
// @Failure      500  {object}  httpx.JSONResponse "Internal Server Error"
// @Router       /api/db/collections/types [patch]
func UpdateSavedCollectionTypes(w http.ResponseWriter, r *http.Request) {
	ctx, ld := logging.CreateLoggingContext(r.Context(), r.URL.Path)
	logAction := ld.AddAction("Change Saved Collection Image Types", logging.LevelInfo)
	ctx = logging.WithCurrentAction(ctx, logAction)

	var req savedCollectionTypesRequest
	var response savedCollectionTypesResponse
	if Err := httpx.DecodeRequestBodyToJSON(ctx, r.Body, &req, "Saved Collection Image Types"); Err.Message != "" {
		httpx.SendResponse(w, ld, response)
		return
	}
	if req.LibraryTitle == "" || req.CollectionTitle == "" {
		logAction.SetError("Missing the collection", "The library title and collection title are required", nil)
		httpx.SendResponse(w, ld, response)
		return
	}
	saved, Err := database.ListSavedCollections(ctx)
	if Err.Message != "" {
		logAction.SetErrorFromInfo(Err)
		httpx.SendResponse(w, ld, response)
		return
	}
	alreadySaved := func(pick database.SavedCollectionPick) bool {
		return slices.ContainsFunc(saved, func(c database.SavedCollection) bool {
			return c.LibraryTitle == req.LibraryTitle && c.ImageType == pick.ImageType && c.SetID == pick.SetID &&
				((req.CollectionTMDB_ID != "" && c.CollectionTMDB_ID == req.CollectionTMDB_ID) || c.CollectionTitle == req.CollectionTitle)
		})
	}
	seen := []string{}
	for _, pick := range req.Types {
		if !slices.Contains(models.CollectionImageTypes, pick.ImageType) || pick.SetID == "" || slices.Contains(seen, pick.ImageType) {
			logAction.SetError("Not a valid image type", "Each collection image type is picked once, from a set", map[string]any{"image_type": pick.ImageType, "set_id": pick.SetID})
			httpx.SendResponse(w, ld, response)
			return
		}
		if !models.MediaServerTakesImage(config.Current.MediaServer.Type, pick.ImageType) && !alreadySaved(pick) {
			logAction.SetError("Your media server doesn't take this image type", "", map[string]any{"image_type": pick.ImageType, "media_server": config.Current.MediaServer.Type})
			httpx.SendResponse(w, ld, response)
			return
		}
		seen = append(seen, pick.ImageType)
	}
	if len(req.Types) == 0 {
		logAction.SetError("No image types picked", "Delete the saved collection instead", nil)
		httpx.SendResponse(w, ld, response)
		return
	}

	added, Err := database.SetSavedCollectionTypes(ctx, req.SavedCollectionKey, req.Types)
	if Err.Message != "" {
		logAction.SetErrorFromInfo(Err)
		httpx.SendResponse(w, ld, response)
		return
	}
	response.Added = added
	if len(added) > 0 {
		queued, err := autodownload.QueueEditedSavedCollection(ctx, req.SavedCollectionKey)
		response.Queued = queued
		if err != nil {
			response.Problem = err.Error()
		}
	}
	httpx.SendResponse(w, ld, response)
}
