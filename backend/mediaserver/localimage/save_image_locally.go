package localimage

import (
	"aura/cache"
	"aura/config"
	"aura/logging"
	"aura/models"
	"aura/utils"
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"maps"
	"os"
	"path"
	"slices"
	"strings"
	"time"
)

// SaveImageLocally saves the image next to the content, or to SaveImagesLocally.Path if it is set
// getMediaItemDetails is the media server's GetMediaItemDetails, used when the item does not have its file info
func SaveImageLocally(ctx context.Context, item *models.MediaItem, imageFile models.ImageFile, imageData []byte, imageType string,
	getMediaItemDetails func(ctx context.Context, item *models.MediaItem) (found bool, Err logging.LogErrorInfo)) (Err logging.LogErrorInfo) {
	serverType := config.Current.MediaServer.Type
	ctx, logAction := logging.AddSubActionToContext(ctx, fmt.Sprintf(
		"%s: Saving %s Image for %s",
		serverType, utils.GetFileDownloadName(item.Title, imageFile), utils.MediaItemInText(*item),
	), logging.LevelDebug)
	defer logAction.Complete()

	Err = logging.LogErrorInfo{}

	// The image extension must match the actual downloaded content type
	ext := utils.GetExtensionFromContentType(imageType)

	// If the item does not have its file info, get the full details from the media server
	if (item.Type == "movie" && item.Movie == nil) || (item.Type == "show" && item.Series == nil) {
		_, Err = getMediaItemDetails(ctx, item)
		if Err.Message != "" {
			return Err
		}
		logAction.AppendResult("fetched_item_from_server", true)
	}
	location, Err := findImageLocation(logAction, *item, imageFile, ext)
	if Err.Message != "" {
		return Err
	}
	savedFilePath := location.Path
	newFilePath := path.Dir(savedFilePath)

	createFileAction := logAction.AddSubAction("Saving Image to New File Path", logging.LevelDebug)

	// Ensure the directory exists
	err := os.MkdirAll(newFilePath, os.ModePerm)
	if err != nil {
		createFileAction.SetError("Failed to create directory", "Ensure the directory can be created",
			map[string]any{
				"error": err.Error(),
				"path":  newFilePath,
			})
		return *createFileAction.Error
	}

	// Create the new file
	newFile, err := os.Create(savedFilePath)
	if err != nil {
		createFileAction.SetError("Failed to create file", "Ensure the file can be created",
			map[string]any{
				"error": err.Error(),
				"path":  savedFilePath,
			})
		return *createFileAction.Error
	}
	defer newFile.Close()

	// Write the image data to the new file
	_, err = newFile.Write(imageData)
	if err != nil {
		createFileAction.SetError("Failed to write image data to file", "Ensure the file is writable",
			map[string]any{
				"error": err.Error(),
				"path":  savedFilePath,
			})
		return *createFileAction.Error
	}
	createFileAction.AppendResult("saved_file_path", savedFilePath)
	createFileAction.Complete()

	if makeFileBytesUnique(savedFilePath) == nil {
		cleanUpInBackground(savedFilePath, location.Titlecard, location.EpisodeFileName)
	}

	return Err
}

// imageLocation is where an image is saved
type imageLocation struct {
	Path            string
	Titlecard       *titlecardName // Set for a titlecard named from its episode file
	EpisodeFileName string
}

// findImageLocation is where an image is saved for an item that has its file info
func findImageLocation(logAction *logging.LogAction, item models.MediaItem, imageFile models.ImageFile, ext string) (location imageLocation, Err logging.LogErrorInfo) {
	serverType := config.Current.MediaServer.Type
	newFilePath := ""
	getFilePathAction := logAction.AddSubAction(fmt.Sprintf("Determining File Path for %s ('%s')", imageFile.Type, item.Title), logging.LevelTrace)

	if item.Type == "movie" && (item.Movie == nil || item.Movie.File.Path == "") {
		getFilePathAction.SetError("Failed to determine file path for movie", fmt.Sprintf("%s did not return a file for this movie", serverType),
			map[string]any{
				"rating_key": item.RatingKey,
			})
		return imageLocation{}, *getFilePathAction.Error
	}

	// The folder the image is saved in, its name comes from its name template
	episodePath := ""
	switch item.Type {
	case "movie":
		newFilePath = path.Dir(item.Movie.File.Path)
		getFilePathAction.AppendResult("movie_file_path", newFilePath)
	case "show":
		newFilePath = item.Series.Location
		getFilePathAction.AppendResult("series_location", newFilePath)
		// Titlecards are saved next to their episode
		if imageFile.Type == "titlecard" {
			episodePath = getEpisodePathFromImageFile(item, imageFile)
			getFilePathAction.AppendResult("episode_path_lookup", episodePath)
			if episodePath == "" {
				getFilePathAction.SetError("Failed to determine file path for titlecard",
					fmt.Sprintf("Could not find episode path in %s data", serverType),
					map[string]any{
						"rating_key": item.RatingKey,
					})
				return imageLocation{}, *getFilePathAction.Error
			}
			newFilePath = path.Dir(episodePath)
		}
	default:
		getFilePathAction.SetError("Unsupported Media Item Type for Poster Update",
			"Only 'movie' and 'show' types are supported for poster updates",
			map[string]any{
				"item_type": item.Type,
			})
		return imageLocation{}, *getFilePathAction.Error
	}
	getFilePathAction.AppendResult("newFilePath", newFilePath)
	getFilePathAction.Complete()

	if config.Current.Images.SaveImagesLocally.Enabled && config.Current.Images.SaveImagesLocally.Path != "" {
		newPathAction := logAction.AddSubAction("Building New File Path for Local Image Save", logging.LevelDebug)
		// Build newFilePath based on library, content, and config path
		libraryRoot := ""
		libSection, exists := cache.LibraryStore.GetSectionByTitle(item.LibraryTitle)
		newPathAction.AppendResult("library_title", item.LibraryTitle)
		if exists && len(libSection.Paths) > 0 {
			newPathAction.AppendResult("library_found_in_cache", true)
			// Library exists in cache (e.g. /data/media/movies or /data/media/shows)
			if len(libSection.Paths) > 1 {
				newPathAction.AppendResult("multiple_library_paths_found", true)
				// If there are multiple library paths, we need to determine which one is correct based on the item path
				itemPath := ""
				if item.Movie != nil {
					itemPath = item.Movie.File.Path
				} else if item.Series != nil {
					itemPath = item.Series.Location
				}
				newPathAction.AppendResult("item_path_for_library_determination", itemPath)

				for _, libPath := range libSection.Paths {
					if strings.HasPrefix(itemPath, libPath) {
						libraryRoot = libPath
						newPathAction.AppendResult("matched_library_path", libPath)
						break
					}
				}
				if libraryRoot == "" {
					newPathAction.SetError("Failed to match library path for media item",
						"Multiple library paths found but none matched the media item's file path",
						map[string]any{
							"item_path":     itemPath,
							"library_paths": libSection.Paths,
						})
					return imageLocation{}, *newPathAction.Error
				}
			} else {
				libraryRoot = libSection.Paths[0]
			}
			newPathAction.AppendResult("library_root", libraryRoot)

			// Get last part of library root (e.g. "movies" or "shows")
			libraryPath := path.Base(libraryRoot)
			newPathAction.AppendResult("library_path", libraryPath)

			// Get path before library name (e.g. /data/media/)
			remainingLibraryPath := strings.TrimSuffix(libraryRoot, libraryPath)
			newPathAction.AppendResult("remaining_library_path", remainingLibraryPath)

			// Get relative path from newFilePath (e.g. movies/Inception (2020), shows/Breaking Bad/Season 01)
			relativePath := strings.TrimPrefix(newFilePath, remainingLibraryPath)
			relativePath = strings.TrimLeft(relativePath, string(os.PathSeparator))
			newPathAction.AppendResult("relative_path", relativePath)

			// Final path: /local/images/movies/Inception (2020), etc.
			newFilePath = path.Join(config.Current.Images.SaveImagesLocally.Path, relativePath)
			newPathAction.AppendResult("final_path", newFilePath)
		} else {
			newPathAction.AppendResult("library_found_in_cache", false)
			// Fallback: build path from the media server info
			libraryPath := ""
			contentPath := ""
			seasonPath := ""

			if imageFile.Type != "titlecard" {
				// For movies or posters/backdrops
				contentPath = path.Base(newFilePath)
				newPathAction.AppendResult("content_path", contentPath)

				libraryPath = path.Base(path.Dir(newFilePath))
				newPathAction.AppendResult("library_path", libraryPath)

				// Final path:  /local/images/movies/Inception (2020)
				//				/local/images/shows/Breaking Bad
				newFilePath = path.Join(config.Current.Images.SaveImagesLocally.Path, libraryPath, contentPath)
				newPathAction.AppendResult("final_path", newFilePath)
			} else if item.Type == "show" && (imageFile.Type == "titlecard") {
				// For shows with season_posters/titlecard
				seasonPath = path.Base(newFilePath)
				newPathAction.AppendResult("season_path", seasonPath)

				contentPath = path.Base(path.Dir(newFilePath))
				newPathAction.AppendResult("content_path", contentPath)

				libraryPath = path.Base(path.Dir(path.Dir(newFilePath)))
				newPathAction.AppendResult("library_path", libraryPath)

				// Final path: /local/images/shows/Breaking Bad/Season 01
				newFilePath = path.Join(config.Current.Images.SaveImagesLocally.Path, libraryPath, contentPath, seasonPath)
				newPathAction.AppendResult("final_path", newFilePath)
			} else {
				// Error: unable to determine path
				newPathAction.SetError("Failed to determine library path", fmt.Sprintf("Ensure the library exists in %s and has a valid path", serverType),
					map[string]any{
						"title": item.Title,
						"type":  item.Type,
						"file":  imageFile.Type,
					})
				return imageLocation{}, *newPathAction.Error
			}
		}
		newPathAction.Complete()
	}

	// The name template names the file, and can add folders
	itemPath := ""
	if item.Movie != nil {
		itemPath = item.Movie.File.Path
	} else if item.Series != nil {
		itemPath = item.Series.Location
	}
	libraryID, libraryFolder, libraryPaths := "", "", []string{}
	if section, ok := cache.LibraryStore.GetSectionByTitle(item.LibraryTitle); ok {
		libraryID, libraryFolder, libraryPaths = section.ID, libraryFolderName(section.Paths, itemPath), section.Paths
	}
	vars := nameTemplateVars(item, imageFile, libraryID, episodePath)
	vars["LibraryFolderName"] = libraryFolder
	vars["FolderName"] = itemFolderName(item.Type, itemPath, libraryPaths)
	template, standard := nameTemplate(imageFile)
	usedTemplate, usedRoot := template, config.Current.Images.SaveImagesLocally.Path
	templated := templatedPath(usedTemplate, newFilePath, usedRoot, vars, ext)
	if templated == "" {
		usedTemplate, usedRoot = standard, ""
		templated = templatedPath(usedTemplate, newFilePath, usedRoot, vars, ext)
	}
	if templated == "" {
		logAction.SetError("Failed to name the image file", "Check the file names in Settings > Images", map[string]any{"image_type": imageFile.Type})
		return imageLocation{}, *logAction.Error
	}

	// A titlecard named from its episode file also removes aura's titlecards for the episode file it replaced
	var titlecard *titlecardName
	if imageFile.Type == "titlecard" && episodePath != "" {
		marked := maps.Clone(vars)
		marked["EpisodeFileName"] = episodeFileName
		markedPath := templatedPath(usedTemplate, newFilePath, usedRoot, marked, ext)
		if name, found := newTitlecardName(convertWindowsPathToDockerPath(markedPath), convertWindowsPathToDockerPath(path.Dir(templated)),
			convertWindowsPathToDockerPath(path.Dir(episodePath))); found {
			titlecard = &name
		}
	}
	logAction.AppendResult("name_template", template)
	return imageLocation{Path: convertWindowsPathToDockerPath(templated), Titlecard: titlecard, EpisodeFileName: vars["EpisodeFileName"]}, logging.LogErrorInfo{}
}

// SavedInSamePlace is whether aura already saved the image where it would save it for the item now.
// before is the item as it was when the image was saved.
func SavedInSamePlace(before, now models.MediaItem, imageFile models.ImageFile) bool {
	if !config.Current.Images.SaveImagesLocally.Enabled || (now.Type == "show" && (before.Series == nil || now.Series == nil)) {
		return false
	}
	// Not logged, as nothing is saved
	oldLocation, Err := findImageLocation(&logging.LogAction{}, before, imageFile, "")
	if Err.Message != "" {
		return false
	}
	newLocation, Err := findImageLocation(&logging.LogAction{}, now, imageFile, "")
	if Err.Message != "" || newLocation.Path != oldLocation.Path {
		return false
	}
	return slices.ContainsFunc(imageExtensions, func(ext string) bool {
		_, found := savedAt(newLocation.Path + ext)
		return found
	})
}

func convertWindowsPathToDockerPath(windowsPath string) string {
	if !config.Current.Images.SaveImagesLocally.RunningOnWindows {
		return windowsPath
	}
	// Replace backslashes with forward slashes
	dockerPath := strings.ReplaceAll(windowsPath, "\\", "/")

	// Handle drive letter conversion (e.g., C:/ to /C/)
	if len(dockerPath) > 1 && dockerPath[1] == ':' {
		driveLetter := string(dockerPath[0])
		dockerPath = "/" + driveLetter + dockerPath[2:]
	}

	return dockerPath
}

func makeFileBytesUnique(filePath string) error {
	f, err := os.OpenFile(filePath, os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		return err
	}
	defer f.Close()

	r := make([]byte, 6)
	if _, err := rand.Read(r); err != nil {
		return err
	}

	tag := fmt.Sprintf("\naura:%s:%s",
		time.Now().UTC().Format("20060102T150405.000000000Z"),
		hex.EncodeToString(r),
	)

	// SVG is XML and cannot have raw text outside the root element.
	if strings.EqualFold(path.Ext(filePath), ".svg") {
		tag = "<!--" + tag + "-->"
	}
	if _, err := f.Write([]byte(tag)); err != nil {
		return err
	}

	now := time.Now()
	return os.Chtimes(filePath, now, now)
}

func getEpisodePathFromImageFile(item models.MediaItem, imageFile models.ImageFile) string {
	seasonNumberFromSet := imageFile.SeasonNumber
	episodeNumberFromSet := imageFile.EpisodeNumber
	if seasonNumberFromSet == nil || episodeNumberFromSet == nil || item.Series == nil {
		return ""
	}
	for _, season := range item.Series.Seasons {
		if season.SeasonNumber == *seasonNumberFromSet {
			for _, episode := range season.Episodes {
				if episode.EpisodeNumber == *episodeNumberFromSet && episode.SeasonNumber == *seasonNumberFromSet {
					return episode.File.Path
				}
			}
		}
	}
	return ""
}
