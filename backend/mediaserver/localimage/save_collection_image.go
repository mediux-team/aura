package localimage

import (
	"aura/cache"
	"aura/config"
	"aura/logging"
	"aura/models"
	"aura/utils"
	"context"
	"fmt"
	"os"
	"path"
)

// SavesCollectionImages is whether collection images are saved, they have no folder so only in Path
func SavesCollectionImages() bool {
	saveLocally := config.Current.Images.SaveImagesLocally
	return saveLocally.Enabled && saveLocally.Path != ""
}

// collectionNameTemplate returns the collection image's name template, and its standard name
func collectionNameTemplate(imageType string) (template, standard string) {
	templates := config.Current.Images.SaveImagesLocally.NameTemplates
	defaults := config.DefaultImageNameTemplates()
	switch imageType {
	case "collection_poster":
		template, standard = templates.CollectionPoster, defaults.CollectionPoster
	case "collection_backdrop":
		template, standard = templates.CollectionBackdrop, defaults.CollectionBackdrop
	case "collection_logo":
		template, standard = templates.CollectionLogo, defaults.CollectionLogo
	case "collection_square_art":
		template, standard = templates.CollectionSquareArt, defaults.CollectionSquareArt
	}
	if template == "" {
		template = standard
	}
	return template, standard
}

// collectionNameTemplateVars are the values of the collection file name variables
func collectionNameTemplateVars(collection models.CollectionItem, libraryID string) map[string]string {
	return map[string]string{
		"Title":        collection.Title,
		"TMDBID":       collection.TMDB_ID,
		"LibraryTitle": collection.LibraryTitle,
		"LibraryID":    libraryID,
	}
}

// SaveCollectionImageLocally saves a collection image in SaveImagesLocally.Path, named by its name template
func SaveCollectionImageLocally(ctx context.Context, collection models.CollectionItem, imageFile models.ImageFile, imageData []byte, imageType string) logging.LogErrorInfo {
	ctx, logAction := logging.AddSubActionToContext(ctx, fmt.Sprintf("Saving %s Image for Collection '%s' | %s",
		utils.GetFileDownloadName(collection.Title, imageFile), collection.Title, collection.LibraryTitle), logging.LevelDebug)
	defer logAction.Complete()

	root := config.Current.Images.SaveImagesLocally.Path
	if root == "" {
		logAction.SetError("Collection images are only saved with a Path", "Set the Path in Settings > Images", nil)
		return *logAction.Error
	}

	libraryID, libraryFolder := "", ""
	if section, ok := cache.LibraryStore.GetSectionByTitle(collection.LibraryTitle); ok {
		// The folder of the collection's first movie that has a file
		moviePath := ""
		for _, movie := range collection.MediaItems {
			if movie.Movie != nil && movie.Movie.File.Path != "" {
				moviePath = movie.Movie.File.Path
				break
			}
		}
		libraryID, libraryFolder = section.ID, libraryFolderName(section.Paths, moviePath)
	}
	ext := utils.GetExtensionFromContentType(imageType)
	vars := collectionNameTemplateVars(collection, libraryID)
	vars["LibraryFolderName"] = libraryFolder
	template, standard := collectionNameTemplate(imageFile.Type)
	// A collection has no folder, so its names are always placed from Path
	templated := templatedPath(template, root, root, vars, ext)
	if templated == "" {
		templated = templatedPath(standard, root, root, vars, ext)
	}
	if templated == "" {
		logAction.SetError("Failed to name the image file", "Check the collection file names in Settings > Images", map[string]any{"image_type": imageFile.Type})
		return *logAction.Error
	}
	logAction.AppendResult("name_template", template)

	savedFilePath := convertWindowsPathToDockerPath(templated)
	folder := path.Dir(savedFilePath)
	if err := os.MkdirAll(folder, os.ModePerm); err != nil {
		logAction.SetError("Failed to create directory", "Ensure the directory can be created", map[string]any{"error": err.Error(), "path": folder})
		return *logAction.Error
	}
	if err := os.WriteFile(savedFilePath, imageData, 0o666); err != nil {
		logAction.SetError("Failed to write image data to file", "Ensure the file is writable", map[string]any{"error": err.Error(), "path": savedFilePath})
		return *logAction.Error
	}
	logAction.AppendResult("saved_file_path", savedFilePath)
	if makeFileBytesUnique(savedFilePath) == nil {
		cleanUpInBackground(savedFilePath, nil, "")
	}
	return logging.LogErrorInfo{}
}
