package localimage

import (
	"aura/config"
	"aura/models"
	"os"
	"path/filepath"
	"testing"
)

// An image is in the same place only when its path didn't change and aura's file is still there
func TestSavedInSamePlace(t *testing.T) {
	previous := config.Current
	t.Cleanup(func() { config.Current = previous })

	number := 1
	poster := models.ImageFile{Type: "poster"}
	titlecard := models.ImageFile{Type: "titlecard", SeasonNumber: &number, EpisodeNumber: &number}
	movie := func(file string) models.MediaItem {
		return models.MediaItem{Type: "movie", Title: "Dune", TMDB_ID: "438631", LibraryTitle: "Not Cached", Movie: &models.MediaItemMovie{File: models.MediaItemFile{Path: file}}}
	}
	show := func(location, file string) models.MediaItem {
		return models.MediaItem{Type: "show", Title: "Severance", TMDB_ID: "95396", LibraryTitle: "Not Cached", Series: &models.MediaItemSeries{Location: location, Seasons: []models.MediaItemSeason{
			{SeasonNumber: 1, Episodes: []models.MediaItemEpisode{{SeasonNumber: 1, EpisodeNumber: 1, File: models.MediaItemFile{Path: file}}}}}}}
	}
	byID := config.Config_ImageNameTemplates{Poster: "/{{TMDBID}}/poster", Titlecard: "/{{TMDBID}}/S{{SeasonNumber}}E{{EpisodeNumber}}"}

	tests := []struct {
		name        string
		templates   config.Config_ImageNameTemplates
		before, now models.MediaItem
		image       models.ImageFile
		saved       string // The file aura saved, in the Path folder
		untagged    bool   // Another app made the file
		off         bool   // Save Images Locally is off
		want        bool
	}{
		{name: "mp4 to mkv in the same folder", before: movie("/media/movies/Dune/Dune.mp4"), now: movie("/media/movies/Dune/Dune.mkv"), image: poster, saved: "movies/Dune/poster.jpg", want: true},
		{name: "another image extension", before: movie("/media/movies/Dune/Dune.mp4"), now: movie("/media/movies/Dune/Dune.mkv"), image: poster, saved: "movies/Dune/poster.png", want: true},
		{name: "a new folder", before: movie("/media/movies/Dune/Dune.mkv"), now: movie("/media/movies/Dune (2021)/Dune.mkv"), image: poster, saved: "movies/Dune/poster.jpg"},
		{name: "a new folder with names from the TMDB ID", templates: byID, before: movie("/media/movies/Dune/Dune.mkv"), now: movie("/disk2/films/Dune (2021)/Dune.mkv"), image: poster, saved: "438631/poster.jpg", want: true},
		{name: "the saved file is gone", before: movie("/media/movies/Dune/Dune.mp4"), now: movie("/media/movies/Dune/Dune.mkv"), image: poster},
		{name: "the file isn't aura's", before: movie("/media/movies/Dune/Dune.mp4"), now: movie("/media/movies/Dune/Dune.mkv"), image: poster, saved: "movies/Dune/poster.jpg", untagged: true},
		{name: "Save Images Locally is off", before: movie("/media/movies/Dune/Dune.mp4"), now: movie("/media/movies/Dune/Dune.mkv"), image: poster, saved: "movies/Dune/poster.jpg", off: true},
		{name: "an episode with a new file name", before: show("/tv/Severance", "/tv/Severance/Season 01/S01E01 WEB.mkv"), now: show("/tv/Severance", "/tv/Severance/Season 01/S01E01 BluRay.mkv"), image: titlecard, saved: "tv/Severance/Season 01/S01E01 WEB-thumb.jpg"},
		{name: "an episode with a new file name and names from the TMDB ID", templates: byID, before: show("/tv/Severance", "/tv/Severance/Season 01/S01E01 WEB.mkv"), now: show("/tv2/Severance", "/tv2/Severance/Season 01/S01E01 BluRay.mkv"), image: titlecard, saved: "95396/S01E01.jpg", want: true},
		{name: "an episode that wasn't there before", templates: byID, before: show("/tv/Severance", ""), now: show("/tv/Severance", "/tv/Severance/Season 01/S01E01.mkv"), image: titlecard, saved: "95396/S01E01.jpg"},
		{name: "a show without its seasons", before: models.MediaItem{Type: "show"}, now: show("/tv/Severance", ""), image: poster},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			folder := t.TempDir()
			config.Current.Images.SaveImagesLocally = config.Config_SaveImagesLocally{Enabled: !tt.off, Path: folder, NameTemplates: tt.templates}
			if tt.saved != "" {
				file := filepath.Join(folder, tt.saved)
				if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(file, []byte("image"), 0o644); err != nil {
					t.Fatal(err)
				}
				if !tt.untagged {
					if err := makeFileBytesUnique(file); err != nil {
						t.Fatal(err)
					}
				}
			}
			if got := SavedInSamePlace(tt.before, tt.now, tt.image); got != tt.want {
				t.Errorf("SavedInSamePlace = %v, want %v", got, tt.want)
			}
		})
	}
}
