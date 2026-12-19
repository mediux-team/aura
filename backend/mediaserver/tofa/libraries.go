package tofa

import (
	"aura/cache"
	"aura/config"
	"aura/logging"
	"aura/models"
	"aura/utils/httpx"
	"context"
	"fmt"
)

func (t *Tofa) GetLibrarySections(ctx context.Context, msConfig config.Config_MediaServer) (sections []models.LibrarySection, Err logging.LogErrorInfo) {
	ctx, logAction := logging.AddSubActionToContext(ctx, "Tofa: Fetching Library Sections", logging.LevelDebug)
	defer logAction.Complete()

	sections = []models.LibrarySection{}

	u, err := apiURL(msConfig.URL, "libraries")
	if err != nil {
		logAction.SetError(logging.Error_BaseUrlParsing(err))
		return sections, *logAction.Error
	}

	// Asked for once a load, as every library's details come from it
	_, respBody, Err := makeRequest(httpx.Reusable(ctx), msConfig, u.String(), "GET", nil)
	if Err.Message != "" {
		logAction.SetErrorFromInfo(Err)
		return sections, *logAction.Error
	}

	var libraries []TofaLibrary
	Err = httpx.DecodeResponseToJSON(ctx, respBody, &libraries, "Tofa Library Sections Response")
	if Err.Message != "" {
		logAction.SetErrorFromInfo(Err)
		return sections, *logAction.Error
	}
	logAction.AppendResult("total_sections", len(libraries))

	for _, library := range libraries {
		sectionType := map[string]string{
			"movie": "movie",
			"tv":    "show",
		}[library.MediaType]
		if sectionType == "" {
			logAction.AppendWarning(fmt.Sprintf("skipped '%s'", library.Name), map[string]string{"type": library.MediaType})
			continue
		}
		section := models.LibrarySection{}
		section.ID = library.ID
		section.Title = library.Name
		section.Type = sectionType
		section.Paths = library.Paths
		sections = append(sections, section)
	}

	logAction.AppendResult("found", len(sections))
	return sections, logging.LogErrorInfo{}
}

func (t *Tofa) GetLibrarySectionDetails(ctx context.Context, library *models.LibrarySection) (found bool, Err logging.LogErrorInfo) {
	ctx, logAction := logging.AddSubActionToContext(ctx, fmt.Sprintf(
		"Tofa: Fetching Details for Library Section: %s", library.Title,
	), logging.LevelDebug)
	defer logAction.Complete()

	sections, Err := t.GetLibrarySections(ctx, t.Config)
	if Err.Message != "" {
		logAction.SetErrorFromInfo(Err)
		return false, *logAction.Error
	}

	for _, section := range sections {
		if section.Title == library.Title {
			library.ID = section.ID
			library.Type = section.Type
			library.Paths = section.Paths
			logAction.SetOutcomef("%s library, %d folders", library.Type, len(library.Paths))
			return true, logging.LogErrorInfo{}
		}
	}

	logAction.SetError("Library section not found", fmt.Sprintf("Ensure the library section '%s' exists on the Tofa server.", library.Title), map[string]any{
		"LibrarySectionTitle": library.Title,
	})
	return false, *logAction.Error
}

func libraryStore(msConfig config.Config_MediaServer) *cache.MediaServerLibraryCache {
	return cache.MediaServerLibraryStore(msConfig.ID, msConfig.IsMain())
}

// libraryID is the Tofa ID of one of aura's libraries, the config only has its title
func (t *Tofa) libraryID(ctx context.Context, libraryTitle string) (string, logging.LogErrorInfo) {
	if cached, found := libraryStore(t.Config).GetSectionByTitle(libraryTitle); found && cached.ID != "" {
		return cached.ID, logging.LogErrorInfo{}
	}
	section := models.LibrarySection{LibrarySectionBase: models.LibrarySectionBase{Title: libraryTitle}}
	found, Err := t.GetLibrarySectionDetails(ctx, &section)
	if Err.Message != "" {
		return "", Err
	}
	if !found || section.ID == "" {
		return "", logging.LogErrorInfo{Message: fmt.Sprintf("Library '%s' was not found on the Tofa server", libraryTitle)}
	}
	return section.ID, logging.LogErrorInfo{}
}

// libraryTitle is the title of a Tofa library from its ID
func (t *Tofa) libraryTitle(ctx context.Context, libraryID string) string {
	sections, Err := t.GetLibrarySections(httpx.Reusable(ctx), t.Config)
	if Err.Message != "" {
		return ""
	}
	for _, section := range sections {
		if section.ID == libraryID {
			return section.Title
		}
	}
	return ""
}
