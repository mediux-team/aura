package routes_sonarr_radarr

import (
	"aura/database"
	downloadqueue "aura/download/queue"
	"aura/logging"
	"aura/mediaserver"
	"aura/mediux"
	"aura/models"
	"aura/utils"
	"aura/utils/httpx"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
)

type RadarrWebhookPayload struct {
	EventType    string       `json:"eventType"`
	IsUpgrade    bool         `json:"isUpgrade"`
	Movie        RadarrMovie  `json:"movie"`
	MovieFile    SonarrFile   `json:"movieFile"`         // For imports
	RenamedFiles []SonarrFile `json:"renamedMovieFiles"` // For renames
}

type RadarrMovie struct {
	Title  string `json:"title"`
	TmdbID int    `json:"tmdbId"`
}

// files is the movie files that were imported or renamed
func (payload RadarrWebhookPayload) files() []SonarrFile {
	if payload.EventType == "Rename" {
		return payload.RenamedFiles
	}
	if payload.MovieFile == (SonarrFile{}) {
		return nil
	}
	return []SonarrFile{payload.MovieFile}
}

// How often and how many times the media server is asked for a movie's new file
const (
	radarrRetrySleep = 10 * time.Second
	radarrMaxTries   = 6
)

// radarrSlots is how many movies are looked up at once, as Radarr sends a webhook for each movie it renames
var radarrSlots = make(chan struct{}, 4)

// Set in tests
var (
	processRadarrWebhook = processRadarrEvent
	findMovieWithFile    = mediaserver.FindMovieWithFile
	getLatestMovieSet    = mediux.GetLatestSet
	addRadarrJob         = downloadqueue.AddToQueue
)

// RadarrWebhookHandler godoc
// @Summary      Radarr Webhook
// @Description  Receives Radarr's "On File Import", "On File Upgrade" and "On Rename" webhook events, and applies the movie's saved images again. Requires HTTP Basic Auth since Radarr's built-in Webhook connection type has no custom-header support - set the Username field to anything, and the Password field to your aura API key (Settings > Auth).
// @Tags         Sonarr/Radarr
// @Accept       json
// @Param        library query string true "Title of the movie library on the main media server"
// @Security     BasicAuth
// @Failure      401  {object}  httpx.UnauthorizedResponse "Unauthorized - missing or invalid Basic Auth"
// @Success      200  {object}  httpx.JSONResponse
// @Router       /api/radarr/webhook [post]
func RadarrWebhookHandler(w http.ResponseWriter, r *http.Request) {
	ctx, ld := logging.CreateLoggingContext(r.Context(), r.URL.Path)
	logAction := ld.AddAction("Handle Radarr Webhook", logging.LevelInfo)
	ctx = logging.WithCurrentAction(ctx, logAction)

	libraryTitle := r.URL.Query().Get("library")
	if libraryTitle == "" {
		logAction.SetError("Missing library parameter", "The 'library' URL parameter is required", nil)
		httpx.SendResponse(w, ld, nil)
		return
	}

	var payload RadarrWebhookPayload
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		http.Error(w, "Invalid payload", http.StatusBadRequest)
		return
	}

	// Other events, like Test, only need an answer
	if payload.EventType != "Download" && payload.EventType != "Rename" {
		logAction.AppendResult("event_type", payload.EventType)
		w.WriteHeader(http.StatusOK)
		return
	}
	if payload.Movie.TmdbID == 0 || len(payload.files()) == 0 {
		logAction.AppendResult("skipped", "no movie or file in payload")
		w.WriteHeader(http.StatusOK)
		return
	}

	saved, Err := savedMovie(ctx, strconv.Itoa(payload.Movie.TmdbID), libraryTitle)
	if Err.Message != "" {
		logAction.SetErrorFromInfo(Err)
		httpx.SendResponse(w, ld, nil)
		return
	}

	// Radarr only needs the status code, the rest runs in the background
	w.WriteHeader(http.StatusOK)
	if len(saved) == 0 {
		logAction.AppendResult("skipped", "nothing is saved for the movie")
		return
	}
	followUp := logging.FollowUp(ctx)
	logging.Go("Radarr Webhook", func() { processRadarrWebhook(followUp, payload, libraryTitle, saved) })
}

// savedMovieEdition is what's saved for one edition of a movie
type savedMovieEdition struct {
	sets   []models.DBPosterSetDetail
	assets []models.SavedAsset // The standalone images with Auto Download on
}

// savedMovie is what's saved for the movie, by edition
func savedMovie(ctx context.Context, tmdbID, libraryTitle string) (saved map[string]savedMovieEdition, Err logging.LogErrorInfo) {
	db, Err := database.GetAllSavedSets(ctx, models.DBFilter{ItemTMDB_ID: tmdbID, ItemLibraryTitle: libraryTitle, ItemsPerPage: -1})
	if Err.Message != "" {
		return nil, Err
	}
	saved = map[string]savedMovieEdition{}
	for _, item := range db.Items {
		sets := slices.DeleteFunc(item.PosterSets, func(set models.DBPosterSetDetail) bool {
			return !set.SelectedTypes.ForSetType("movie").Any()
		})
		if item.MediaItem.Type == "movie" && len(sets) > 0 {
			saved[item.MediaItem.Edition] = savedMovieEdition{sets: sets}
		}
	}

	assets, Err := database.ListSavedAssets(ctx, database.SavedAssetsFilter{TMDB_ID: tmdbID, LibraryTitle: libraryTitle, AutoDownload: true})
	if Err.Message != "" {
		return nil, Err
	}
	for _, asset := range assets {
		if asset.Removed {
			continue
		}
		edition := saved[asset.Edition]
		edition.assets = append(edition.assets, asset)
		saved[asset.Edition] = edition
	}
	return saved, logging.LogErrorInfo{}
}

// processRadarrEvent waits for the media server to have the movie's file, then queues its saved images
func processRadarrEvent(ctx context.Context, payload RadarrWebhookPayload, libraryTitle string, saved map[string]savedMovieEdition) {
	kind := fileEventKind(payload.EventType, payload.IsUpgrade)
	ctx, ld := logging.CreateLoggingContext(ctx, "Handle Radarr Webhook Background Task")
	defer ld.Recover()
	action := ld.AddAction(fmt.Sprintf("Radarr Webhook: Processing %s for '%s' [%s]", kind, payload.Movie.Title, libraryTitle), logging.LevelInfo)
	ctx = logging.WithCurrentAction(ctx, action)
	defer ld.Log()
	defer action.Complete()

	movie, found := waitForMovieFile(ctx, payload, libraryTitle, saved)
	if !found {
		action.AppendWarning("movie", "The media server didn't have the movie's file in time")
		return
	}

	reasonTitle, reason := "New Download", "Radarr downloaded the movie, so aura applied its images."
	switch kind {
	case "Upgrade":
		reasonTitle, reason = "Upgrade", "Radarr upgraded the movie's file, so aura applied its images again."
	case "Rename":
		reasonTitle, reason = "Rename", "Radarr renamed the movie's file, so aura applied its images again."
	}
	job := radarrJob(ctx, movie, saved[movie.Edition], reasonTitle, reason)
	if len(job.PosterSets) == 0 && len(job.Assets) == 0 {
		action.SetOutcome("no images to apply")
		return
	}
	if Err := addRadarrJob(ctx, job); Err.Message != "" {
		action.SetError("Failed to add the movie's images to the Download Queue", Err.Message, nil)
		return
	}
	action.SetOutcomef("%d sets and %d standalone images queued", len(job.PosterSets), len(job.Assets))
}

// waitForMovieFile waits until the media server has the movie's new file. When it never does,
// the movie is used as it is if only one saved edition was found, as another version's file isn't listed.
func waitForMovieFile(ctx context.Context, payload RadarrWebhookPayload, libraryTitle string, saved map[string]savedMovieEdition) (movie models.MediaItem, found bool) {
	_, logAction := logging.AddSubActionToContext(ctx, "Waiting for the media server to have the movie's file", logging.LevelDebug)
	defer logAction.Complete()

	isSaved := func(item models.MediaItem) bool { _, ok := saved[item.Edition]; return ok }
	hasFile := func(item models.MediaItem) bool {
		return isSaved(item) && item.Movie != nil && slices.ContainsFunc(payload.files(), func(file SonarrFile) bool {
			return isSameFile(item.Movie.File.Path, file)
		})
	}
	for try := 1; ; try++ {
		// The first wait lets the media server find the file
		time.Sleep(radarrRetrySleep)
		movie, found, loaded := findRadarrMovie(ctx, libraryTitle, strconv.Itoa(payload.Movie.TmdbID), hasFile)
		if found {
			logAction.SetOutcomef("%s, found on try %d", utils.MediaItemInText(movie), try)
			return movie, true
		}
		if try < radarrMaxTries {
			continue
		}
		loaded = slices.DeleteFunc(loaded, func(item models.MediaItem) bool { return !isSaved(item) })
		if len(loaded) != 1 {
			return movie, false
		}
		logAction.AppendWarning("file", "The media server doesn't list the new file, using the movie it has")
		return loaded[0], true
	}
}

// findRadarrMovie is findMovieWithFile, for a few movies at once
func findRadarrMovie(ctx context.Context, libraryTitle, tmdbID string, hasFile func(models.MediaItem) bool) (models.MediaItem, bool, []models.MediaItem) {
	radarrSlots <- struct{}{}
	defer func() { <-radarrSlots }()
	return findMovieWithFile(ctx, libraryTitle, tmdbID, hasFile)
}

// radarrJob is the Download Queue job that applies the movie's saved images again, the latest ones on MediUX
func radarrJob(ctx context.Context, movie models.MediaItem, saved savedMovieEdition, reasonTitle, reason string) models.DBSavedItem {
	job := models.DBSavedItem{MediaItem: movie, Source: models.SourceRadarrWebhook}
	for _, dbSet := range saved.sets {
		latest, Err := getLatestMovieSet(ctx, dbSet.ID, dbSet.Type, movie)
		if Err.Message != "" {
			logging.Event(ctx, logging.LevelWarn, "Failed to get a saved set from MediUX", map[string]any{"set_id": dbSet.ID, "error": Err.Message})
			continue
		}
		// A collection set has other movies' images too
		latest.Images = slices.DeleteFunc(latest.Images, func(image models.ImageFile) bool { return image.ItemTMDB_ID != movie.TMDB_ID })
		update := dbSet
		update.PosterSet = latest
		update.OnlyImages = nil
		for _, image := range latest.Images {
			if models.ImageIsSelected(movie, dbSet.SelectedTypes, image) {
				update.OnlyImages = append(update.OnlyImages, models.QueuedImage{ID: image.ID, Type: image.Type, ReasonTitle: reasonTitle, Reason: reason})
			}
		}
		if len(update.OnlyImages) > 0 {
			job.PosterSets = append(job.PosterSets, update)
		}
	}
	for _, asset := range saved.assets {
		job.Assets = append(job.Assets, models.QueuedAsset{StandaloneAsset: asset.StandaloneAsset, AutoDownload: asset.AutoDownload, ReasonTitle: reasonTitle, Reason: reason})
	}
	return job
}

// fileEventKind is what Sonarr or Radarr did with the files: Download, Upgrade or Rename
func fileEventKind(eventType string, isUpgrade bool) string {
	switch {
	case eventType == "Rename":
		return "Rename"
	case isUpgrade:
		return "Upgrade"
	}
	return "Download"
}

// isSameFile is whether the media server's path is the file from Sonarr or Radarr.
// They can have different folders, so only the path inside the show or movie's folder is compared.
func isSameFile(serverPath string, file SonarrFile) bool {
	name := slashPath(file.RelativePath)
	if name == "" {
		name = fileName(file.Path)
	}
	return name != "" && strings.HasSuffix("/"+slashPath(serverPath), "/"+name)
}
