package plex

import (
	"aura/cache"
	"aura/config"
	"aura/logging"
	"aura/models"
	"aura/utils"
	"context"
	"fmt"
	"net/url"
	"path"
	"slices"
	"strings"
)

// The most seasons or episodes one request removes a label from
const labelItemsPerRequest = 100

// isOverlayLabel is whether it's the label Kometa adds to each movie, show, season and episode it has added overlays to
func isOverlayLabel(label string) bool {
	return strings.EqualFold(label, "Overlay")
}

// removedLabels is the labels to remove from the movie or show. Overlay stays unless its poster was applied, Kometa uses it to know the poster has its overlay.
func removedLabels(remove []string, posterApplied bool) []string {
	if posterApplied {
		return remove
	}
	return slices.DeleteFunc(slices.Clone(remove), isOverlayLabel)
}

// itemPosterApplied is whether the item's own poster is among the applied images
func itemPosterApplied(item models.MediaItem, applied []models.ImageFile) bool {
	return slices.ContainsFunc(applied, func(image models.ImageFile) bool {
		return image.Type == "poster" && (image.ItemTMDB_ID == "" || image.ItemTMDB_ID == item.TMDB_ID)
	})
}

// appliedKeys is the rating keys of the seasons or episodes an image of the type was applied to
func appliedKeys(item models.MediaItem, applied []models.ImageFile, imageType string) []string {
	keys := []string{}
	if item.Type != "show" || item.Series == nil {
		return keys
	}
	for _, image := range applied {
		if image.Type != imageType {
			continue
		}
		if key := getItemRatingKeyFromImageFile(item, image); key != "" && !slices.Contains(keys, key) {
			keys = append(keys, key)
		}
	}
	return keys
}

// removeOverlayFromSeasonsAndEpisodes removes the Overlay label from each season with a new poster and each episode with a new titlecard,
// so Kometa adds its overlays to the new image
func (p *Plex) removeOverlayFromSeasonsAndEpisodes(ctx context.Context, sectionID, label string, item models.MediaItem, applied []models.ImageFile) {
	for _, kind := range []struct{ name, imageType, plexType string }{
		{"Seasons", "season_poster", "3"},
		{"Episodes", "titlecard", "4"},
	} {
		keys := appliedKeys(item, applied, kind.imageType)
		if len(keys) == 0 {
			continue
		}
		func() {
			ctx, logAction := logging.AddSubActionToContext(ctx, fmt.Sprintf("Plex: Removing the %s Label from %s", label, kind.name), logging.LevelDebug)
			defer logAction.Complete()
			logAction.AppendResult("count", len(keys))

			u, err := url.Parse(p.Config.URL)
			if err != nil {
				logAction.SetError("Failed to parse Plex URL", "Ensure that the Plex URL in the configuration is valid", map[string]any{"error": err.Error()})
				return
			}
			u.Path = path.Join(u.Path, "library", "sections", sectionID, "all")
			for chunk := range slices.Chunk(keys, labelItemsPerRequest) {
				u.RawQuery = url.Values{"type": {kind.plexType}, "id": {strings.Join(chunk, ",")}, "label[].tag.tag-": {label}}.Encode()
				if _, _, Err := makeRequest(ctx, p.Config, u.String(), "PUT", nil); Err.Message != "" {
					return
				}
			}
		}()
	}
}

// libraryID is the ID of one of aura's libraries. Right after a start the library cache doesn't have it yet, so Plex is asked.
func (p *Plex) libraryID(ctx context.Context, libraryTitle string) (string, logging.LogErrorInfo) {
	store := cache.MediaServerLibraryStore(p.Config.ID, p.Config.IsMain())
	if cached, found := store.GetSectionByTitle(libraryTitle); found && cached.ID != "" {
		return cached.ID, logging.LogErrorInfo{}
	}

	section := models.LibrarySection{LibrarySectionBase: models.LibrarySectionBase{Title: libraryTitle}}
	found, Err := p.GetLibrarySectionDetails(ctx, &section)
	if Err.Message != "" {
		return "", Err
	}
	if !found || section.ID == "" {
		return "", logging.LogErrorInfo{Message: fmt.Sprintf("Library '%s' was not found on the Plex server", libraryTitle)}
	}
	return section.ID, logging.LogErrorInfo{}
}

// AddLabelToMediaItem adds and removes the labels in the settings. applied is the images just applied, Overlay is only removed from what they were applied to.
func (p *Plex) AddLabelToMediaItem(ctx context.Context, item models.MediaItem, selectedTypes models.SelectedTypes, applied []models.ImageFile) (Err logging.LogErrorInfo) {
	ctx, logAction := logging.AddSubActionToContext(ctx,
		fmt.Sprintf("Plex: Adding Labels to %s", utils.MediaItemInText(item)),
		logging.LevelInfo)
	defer logAction.Complete()

	// Do one last check to ensure we are a Plex server
	if p.Config.Type != "Plex" {
		return logging.LogErrorInfo{}
	} else if len(config.Current.LabelsAndTags.Applications) == 0 {
		return logging.LogErrorInfo{}
	}

	if item.Type != "movie" && item.Type != "show" {
		logAction.AppendWarning("outcome", "skipped")
		logAction.AppendWarning("reason", "unsupported_media_type")
		return logging.LogErrorInfo{}
	} else if item.RatingKey == "" {
		logAction.AppendWarning("outcome", "skipped")
		logAction.AppendWarning("reason", "missing_rating_key")
		return logging.LogErrorInfo{}
	} else if item.LibraryTitle == "" {
		logAction.AppendWarning("outcome", "skipped")
		logAction.AppendWarning("reason", "missing_library_title")
		return logging.LogErrorInfo{}
	} else if item.TMDB_ID == "" {
		logAction.AppendWarning("outcome", "skipped")
		logAction.AppendWarning("reason", "missing_tmdb_id")
		return logging.LogErrorInfo{}
	}

	// Get all of the applications configured for labels and tags
	for _, app := range config.Current.LabelsAndTags.Applications {
		if app.Application != "Plex" {
			continue
		}

		ctx, subAppAction := logging.AddSubActionToContext(ctx, "Processing Plex Labels", logging.LevelDebug)
		defer subAppAction.Complete()

		// Check if we are enabled for this application
		if !app.Enabled {
			subAppAction.AppendWarning("outcome", "skipped")
			subAppAction.AppendWarning("reason", "application disabled")
			continue
		}

		// Check to see there at least one label to add or remove
		if len(app.Add) == 0 && len(app.Remove) == 0 {
			subAppAction.AppendWarning("outcome", "skipped")
			subAppAction.AppendWarning("reason", "no labels to add or remove")
			continue
		}

		sectionID, Err := p.libraryID(ctx, item.LibraryTitle)
		if Err.Message != "" {
			subAppAction.AppendWarning("outcome", "skipped")
			subAppAction.AppendWarning("reason", Err.Message)
			subAppAction.AppendWarning("library_title", item.LibraryTitle)
			continue
		}

		if index := slices.IndexFunc(app.Remove, isOverlayLabel); index >= 0 {
			p.removeOverlayFromSeasonsAndEpisodes(ctx, sectionID, app.Remove[index], item, applied)
		}

		typeNumber := 1
		if item.Type == "show" {
			typeNumber = 2
		}
		subAppAction.AppendResult("type_number", typeNumber)

		// Make a comma-separated string of labels to remove
		itemLabelsToRemove := removedLabels(app.Remove, itemPosterApplied(item, applied))
		labelsToRemove := strings.Join(itemLabelsToRemove, ",")

		// %5B = [
		// %5D = ]
		// Construct the removal parameter for the URL
		// Structure: label%5B%5D.tag.tag-={label1},{label2}
		// Example: label%5B%5D.tag.tag-=Overlay,4K
		removalParam := ""
		if labelsToRemove != "" {
			removalParam = fmt.Sprintf("label%%5B%%5D.tag.tag-=%s", url.QueryEscape(labelsToRemove))
			subAppAction.AppendResult("labels_to_remove", itemLabelsToRemove)
		}

		// Construct the addition parameter for the URL
		// Structure: label%5B{index}%5D.tag.tag={label1},{label2}
		// Example: label%5B0%5D.tag.tag=Overlay&label%5B0%5D.tag.tag=4K
		// Note: The index should start at 0 and increment for each label to add
		labelsToAdd := ""
		additionParams := ""
		if len(app.Add) > 0 || (app.AddLabelTagForSelectedTypes && selectedTypes.Any()) {
			nextLabelIndex := len(app.Add)
			for index, label := range app.Add {
				if index > 0 {
					additionParams += "&"
				}
				additionParams += fmt.Sprintf("label%%5B%d%%5D.tag.tag=%s", index, url.QueryEscape(label))
				labelsToAdd += label
				if index < len(app.Add)-1 {
					labelsToAdd += ","
				}
			}
			if app.AddLabelTagForSelectedTypes {
				for _, label := range selectedTypes.Labels() {
					if labelsToAdd != "" {
						labelsToAdd += ","
					}
					labelsToAdd += label
					if additionParams != "" {
						additionParams += "&"
					}
					additionParams += fmt.Sprintf("label%%5B%d%%5D.tag.tag=%s", nextLabelIndex, url.QueryEscape(label))
					nextLabelIndex++
				}
			}
		}
		if labelsToAdd != "" {
			subAppAction.AppendResult("labels_to_add", strings.Split(labelsToAdd, ","))
		}

		// If no labels to add or remove, return early
		if removalParam == "" && additionParams == "" {
			subAppAction.AppendWarning("outcome", "skipped")
			subAppAction.AppendWarning("reason", "no labels to add or remove after processing")
			continue
		}

		// Combine removal and addition parameters
		var combinedParams string
		if labelsToRemove != "" && additionParams != "" {
			combinedParams = fmt.Sprintf("%s&%s", removalParam, additionParams)
		} else if labelsToRemove != "" {
			combinedParams = fmt.Sprintf("label%%5B%%5D.tag.tag-=%s", url.QueryEscape(labelsToRemove))
		} else if additionParams != "" {
			combinedParams = additionParams
		} else {
			subAppAction.AppendWarning("outcome", "skipped")
			subAppAction.AppendWarning("reason", "no labels to add or remove after processing")
			continue
		}

		// Construct the URL for the Plex API request
		u, err := url.Parse(p.Config.URL)
		if err != nil {
			subAppAction.SetError("failed to parse Plex URL",
				"Ensure that the Plex URL in the configuration is valid",
				map[string]any{
					"error": err.Error(),
					"url":   p.Config.URL,
				})
			continue
		}
		u.Path = path.Join(u.Path, "library", "sections", sectionID, "all")
		query := u.Query()
		query.Set("type", fmt.Sprintf("%d", typeNumber))
		query.Set("id", item.RatingKey)
		u.RawQuery = query.Encode()
		URL := u.String()
		URL += "&" + combinedParams

		// Make the API request to add/remove labels
		_, _, Err = makeRequest(ctx, p.Config, URL, "PUT", nil)
		if Err.Message != "" {
			continue
		}

		subAppAction.AppendResult("outcome", "success")
	}

	return logging.LogErrorInfo{}
}
