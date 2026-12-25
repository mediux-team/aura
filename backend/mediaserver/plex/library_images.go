package plex

import (
	"aura/logging"
	"aura/models"
	"aura/utils/httpx"
	"context"
	"fmt"
	"net/url"
	"path"
	"strconv"
)

// imageListPageSize is how many items are asked for at once, a large library has too many episodes for one response
const imageListPageSize = 1000

// plexImageList is a page of a library with only the fields needed to see what was updated
type plexImageList struct {
	MediaContainer struct {
		TotalSize int              `json:"totalSize"`
		Metadata  []plexListedItem `json:"Metadata"`
	} `json:"MediaContainer"`
}

type plexListedItem struct {
	RatingKey            string `json:"ratingKey"`
	ParentRatingKey      string `json:"parentRatingKey"`
	GrandparentRatingKey string `json:"grandparentRatingKey"`
	Index                *int   `json:"index"`
	ParentIndex          *int   `json:"parentIndex"`
	UpdatedAt            int64  `json:"updatedAt"`
}

// ListLibraryImages calls each for every movie or show in the library, and its seasons and episodes when asked for
func (p *Plex) ListLibraryImages(ctx context.Context, section models.LibrarySection, seasons, episodes bool, each func(models.ListedImages)) logging.LogErrorInfo {
	types := []string{"1"}
	if section.Type == "show" {
		types = []string{"2"}
		if seasons {
			types = append(types, "3")
		}
		if episodes {
			types = append(types, "4")
		}
	}
	for _, plexType := range types {
		overlays := map[string]bool{}
		if Err := p.eachListedItem(ctx, section.ID, plexType, "Overlay", func(item plexListedItem) { overlays[item.RatingKey] = true }); Err.Message != "" {
			return Err
		}
		Err := p.eachListedItem(ctx, section.ID, plexType, "", func(item plexListedItem) {
			listed := models.ListedImages{TitleKey: item.RatingKey, SeasonNumber: -1, EpisodeNumber: -1, RatingKey: item.RatingKey, UpdatedAt: item.UpdatedAt, HasOverlay: overlays[item.RatingKey]}
			switch plexType {
			case "3":
				if item.Index == nil {
					return
				}
				listed.TitleKey, listed.SeasonNumber = item.ParentRatingKey, *item.Index
			case "4":
				if item.Index == nil || item.ParentIndex == nil {
					return
				}
				listed.TitleKey, listed.SeasonNumber, listed.EpisodeNumber = item.GrandparentRatingKey, *item.ParentIndex, *item.Index
			}
			each(listed)
		})
		if Err.Message != "" {
			return Err
		}
	}
	return logging.LogErrorInfo{}
}

// eachListedItem calls each for the library's items of the type, with the label when it isn't empty
func (p *Plex) eachListedItem(ctx context.Context, sectionID, plexType, label string, each func(plexListedItem)) logging.LogErrorInfo {
	u, err := url.Parse(p.Config.URL)
	if err != nil {
		message, help, detail := logging.Error_BaseUrlParsing(err)
		return logging.LogErrorInfo{Message: message, Help: help, Detail: detail}
	}
	u.Path = path.Join(u.Path, "library", "sections", sectionID, "all")
	query := u.Query()
	query.Set("type", plexType)
	if label != "" {
		query.Set("label", label)
	}
	query.Set("X-Plex-Container-Size", strconv.Itoa(imageListPageSize))
	// Leave out the largest parts of each item
	query.Set("excludeFields", "summary,tagline")
	query.Set("excludeElements", "Media,Image,Guid,Role,Director,Writer,Genre,Country,Collection,Rating,UltraBlurColors")

	for start := 0; ; {
		query.Set("X-Plex-Container-Start", strconv.Itoa(start))
		u.RawQuery = query.Encode()
		_, respBody, Err := makeRequest(ctx, p.Config, u.String(), "GET", nil)
		if Err.Message != "" {
			return Err
		}
		var page plexImageList
		if Err = httpx.DecodeResponseToJSON(ctx, respBody, &page, "Plex Library Images Response"); Err.Message != "" {
			return Err
		}
		for _, item := range page.MediaContainer.Metadata {
			each(item)
		}
		start += len(page.MediaContainer.Metadata)
		if len(page.MediaContainer.Metadata) == 0 || start >= page.MediaContainer.TotalSize {
			return logging.LogErrorInfo{}
		}
	}
}

// GetImageFile is the file of the image Plex shows for the item
func (p *Plex) GetImageFile(ctx context.Context, ratingKey, imageType, _ string) ([]byte, logging.LogErrorInfo) {
	_, file, Err := p.shownImage(ctx, ratingKey, imageType, map[string]string{})
	if Err.Message == "" && len(file) == 0 {
		Err.Message = fmt.Sprintf("Plex returned an empty %s image", imageType)
	}
	return file, Err
}
