package localimage

import (
	"aura/config"
	"aura/models"
	"fmt"
	"path"
	"regexp"
	"strings"
)

// Characters a variable's value can't add to a file name, so a title can't make folders
var unsafeNameChars = regexp.MustCompile(`[/\\:*?"<>|]`)

// nameTemplate returns the name template for the image, and its standard name.
// Season 0's poster and backdrop have their own Specials names.
func nameTemplate(imageFile models.ImageFile) (template, standard string) {
	templates := config.Current.Images.SaveImagesLocally.NameTemplates
	defaults := config.DefaultImageNameTemplates()
	specials := imageFile.SeasonNumber != nil && *imageFile.SeasonNumber == 0
	switch imageFile.Type {
	case "poster":
		template, standard = templates.Poster, defaults.Poster
	case "backdrop":
		template, standard = templates.Backdrop, defaults.Backdrop
	case "logo":
		template, standard = templates.Logo, defaults.Logo
	case "square_art":
		template, standard = templates.SquareArt, defaults.SquareArt
	case "thumb":
		template, standard = templates.Thumb, defaults.Thumb
	case "season_poster":
		template, standard = templates.SeasonPoster, defaults.SeasonPoster
		if specials {
			template, standard = templates.SpecialSeasonPoster, defaults.SpecialSeasonPoster
		}
	case "season_backdrop":
		template, standard = templates.SeasonBackdrop, defaults.SeasonBackdrop
		if specials {
			template, standard = templates.SpecialSeasonBackdrop, defaults.SpecialSeasonBackdrop
		}
	case "titlecard":
		template, standard = templates.Titlecard, defaults.Titlecard
	}
	if template == "" {
		template = standard
	}
	return template, standard
}

// nameTemplateVars are the values of the name template variables for an image
func nameTemplateVars(item models.MediaItem, imageFile models.ImageFile, libraryID, episodePath string) map[string]string {
	twoDigits := func(n *int) string {
		if n == nil {
			return ""
		}
		return fmt.Sprintf("%02d", *n)
	}
	episodeFileName := path.Base(episodePath)
	if episodePath == "" {
		episodeFileName = ""
	}
	return map[string]string{
		"Title":           item.Title,
		"Year":            fmt.Sprintf("%d", item.Year),
		"TMDBID":          item.TMDB_ID,
		"LibraryTitle":    item.LibraryTitle,
		"LibraryID":       libraryID,
		"Edition":         item.Edition,
		"SeasonNumber":    twoDigits(imageFile.SeasonNumber),
		"EpisodeNumber":   twoDigits(imageFile.EpisodeNumber),
		"EpisodeFileName": strings.TrimSuffix(episodeFileName, path.Ext(episodeFileName)),
	}
}

// libraryFolderName is the name of the library's folder on disk, like 4kmovies for /data/media/4kmovies.
// With more than one folder, it's the one itemPath is in, else the first.
func libraryFolderName(paths []string, itemPath string) string {
	root := ""
	for _, libraryPath := range paths {
		if itemPath != "" && strings.HasPrefix(itemPath, libraryPath) {
			root = libraryPath
			break
		}
	}
	if root == "" && len(paths) > 0 {
		root = paths[0]
	}
	return lastPathPart(root)
}

// itemFolderName is the item's folder on disk, like Dune (2021): a show's folder, or the folder a movie's file is in.
// A movie file right in a library folder has no folder of its own, so it's the file name without its extension.
func itemFolderName(itemType, itemPath string, libraryPaths []string) string {
	if itemType == "show" {
		return lastPathPart(itemPath)
	}
	folder := strings.TrimRight(itemPath, `/\`)
	if i := strings.LastIndexAny(folder, `/\`); i >= 0 {
		folder = folder[:i]
	}
	for _, libraryPath := range libraryPaths {
		if strings.TrimRight(libraryPath, `/\`) == folder {
			name := lastPathPart(itemPath)
			return strings.TrimSuffix(name, path.Ext(name))
		}
	}
	return lastPathPart(folder)
}

// lastPathPart is the last part of a path, with / or \ between the parts so Windows paths work too
func lastPathPart(p string) string {
	p = strings.TrimRight(p, `/\`)
	if i := strings.LastIndexAny(p, `/\`); i >= 0 {
		return p[i+1:]
	}
	return p
}

// templatedPath is where an image with a name template is saved. The template is placed in folder,
// or from root when it starts with / and root is set. Empty when the template names nothing.
func templatedPath(template, folder, root string, vars map[string]string, ext string) string {
	name := template
	for key, value := range vars {
		// Names from disk are kept as they are, so they match their files and folders
		if key != "EpisodeFileName" && key != "LibraryFolderName" && key != "FolderName" {
			value = strings.TrimSpace(unsafeNameChars.ReplaceAllString(value, ""))
		}
		name = strings.ReplaceAll(name, "{{"+key+"}}", value)
	}
	// Cleaning from / keeps the name in its folder
	name = strings.TrimPrefix(path.Clean("/"+name), "/")
	if name == "" || name == "." {
		return ""
	}
	base := folder
	if strings.HasPrefix(template, "/") && root != "" {
		base = root
	}
	return path.Join(base, name) + ext
}
