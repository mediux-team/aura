package utils

import (
	"aura/models"
	"fmt"
	"strings"
)

func GetFileDownloadName(itemTitle string, imageFile models.ImageFile) string {
	switch imageFile.Type {
	case "poster":
		return "Poster"
	case "backdrop":
		return "Backdrop"
	case "logo":
		return "Logo"
	case "thumb":
		return "Thumb"
	case "square_art":
		return "Square Art"
	case "collection_poster":
		return "Collection Poster"
	case "collection_backdrop":
		return "Collection Backdrop"
	case "collection_logo":
		return "Collection Logo"
	case "collection_square_art":
		return "Collection Square Art"
	case "season_poster", "season_backdrop":
		kind := "Poster"
		if imageFile.Type == "season_backdrop" {
			kind = "Backdrop"
		}
		if imageFile.SeasonNumber == nil {
			return "Season " + kind
		}
		if *imageFile.SeasonNumber == 0 {
			return "Specials " + kind
		}
		return fmt.Sprintf("Season %s %s", FormatIntAsTwoDigitString(*imageFile.SeasonNumber), kind)
	case "titlecard":
		if imageFile.SeasonNumber != nil && imageFile.EpisodeNumber != nil {
			return fmt.Sprintf("S%sE%s Titlecard", FormatIntAsTwoDigitString(*imageFile.SeasonNumber), FormatIntAsTwoDigitString(*imageFile.EpisodeNumber))
		} else if imageFile.SeasonNumber != nil {
			return fmt.Sprintf("S%s Titlecard", FormatIntAsTwoDigitString(*imageFile.SeasonNumber))
		} else if imageFile.EpisodeNumber != nil {
			return fmt.Sprintf("E%s Titlecard", FormatIntAsTwoDigitString(*imageFile.EpisodeNumber))
		} else {
			if imageFile.Title != "" {
				return fmt.Sprintf("%s Titlecard", imageFile.Title)
			}
			return "Titlecard"
		}
	default:
		return fmt.Sprintf("%s - Image", itemTitle)
	}
}

// NotTakenOutcome says an image the media server can't use was only saved, or skipped
func NotTakenOutcome(serverType string, imageFile models.ImageFile, saved bool) string {
	outcome := "skipped"
	if saved {
		outcome = "saved only"
	}
	return fmt.Sprintf("%s, %s has no %s", outcome, serverType, strings.ToLower(GetFileDownloadName("", imageFile)))
}
