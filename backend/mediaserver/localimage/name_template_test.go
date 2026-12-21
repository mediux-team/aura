package localimage

import (
	"aura/config"
	"aura/models"
	"os"
	"path/filepath"
	"testing"
)

func TestTemplatedPath(t *testing.T) {
	season, episode := 1, 5
	movie := models.MediaItem{Title: "Mission: Impossible", Year: 1996, TMDB_ID: "954", LibraryTitle: "Movies"}
	movieVars := nameTemplateVars(movie, models.ImageFile{Type: "poster"}, "8", "")
	showVars := nameTemplateVars(models.MediaItem{Title: "AC/DC Live", Year: 2020, TMDB_ID: "1", LibraryTitle: "TV Shows"},
		models.ImageFile{Type: "titlecard", SeasonNumber: &season, EpisodeNumber: &episode}, "9", "/tv/AC DC Live/Season 01/AC DC Live - S01E05 - Pilot.mkv")

	tests := []struct {
		name, template, folder, root string
		vars                         map[string]string
		want                         string
	}{
		{"in the item's folder", "folder", "/media/movies/Mission Impossible (1996)", "", movieVars, "/media/movies/Mission Impossible (1996)/folder.jpg"},
		{"Agregarr layout from the Path folder", "/{{LibraryTitle}}-{{LibraryID}}/{{Title}} ({{Year}}) tmdb-{{TMDBID}}/poster", "/images/movies/Mission Impossible (1996)", "/agregarr/plex-base-posters", movieVars,
			"/agregarr/plex-base-posters/Movies-8/Mission Impossible (1996) tmdb-954/poster.jpg"},
		{"a leading / without a Path stays in the folder", "/poster", "/media/movies/M", "", movieVars, "/media/movies/M/poster.jpg"},
		{"values can't make folders", "{{Title}}", "/tv/show", "", showVars, "/tv/show/ACDC Live.jpg"},
		{"titlecard names", "S{{SeasonNumber}}E{{EpisodeNumber}} - {{EpisodeFileName}}", "/tv/show/Season 01", "", showVars, "/tv/show/Season 01/S01E05 - AC DC Live - S01E05 - Pilot.jpg"},
		{".. can't leave the folder", "../../../etc/passwd", "/media/movies/M", "", movieVars, "/media/movies/M/etc/passwd.jpg"},
		{"an empty name uses the standard name", "{{Edition}}", "/media/movies/M", "", movieVars, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := templatedPath(tt.template, tt.folder, tt.root, tt.vars, ".jpg"); got != tt.want {
				t.Errorf("templatedPath = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestDefaultNameTemplatesKeepTheStandardNames(t *testing.T) {
	defaults := config.DefaultImageNameTemplates()
	season, episode := 1, 5
	show := models.MediaItem{Title: "Show", Year: 2020, LibraryTitle: "TV"}
	episodePath := "/tv/Show/Season 01/Show - S01E05 - Part: One.mkv"
	tests := []struct {
		template string
		image    models.ImageFile
		want     string
	}{
		{defaults.Poster, models.ImageFile{Type: "poster"}, "/tv/Show/poster.jpg"},
		{defaults.Backdrop, models.ImageFile{Type: "backdrop"}, "/tv/Show/backdrop.jpg"},
		{defaults.Logo, models.ImageFile{Type: "logo"}, "/tv/Show/logo.jpg"},
		{defaults.SquareArt, models.ImageFile{Type: "square_art"}, "/tv/Show/square.jpg"},
		{defaults.Thumb, models.ImageFile{Type: "thumb"}, "/tv/Show/thumb.jpg"},
		{defaults.SeasonPoster, models.ImageFile{Type: "season_poster", SeasonNumber: &season}, "/tv/Show/season01-poster.jpg"},
		{defaults.SeasonBackdrop, models.ImageFile{Type: "season_backdrop", SeasonNumber: &season}, "/tv/Show/season01-backdrop.jpg"},
		// The episode's file name is kept as it is, so the titlecard matches its episode
		{defaults.Titlecard, models.ImageFile{Type: "titlecard", SeasonNumber: &season, EpisodeNumber: &episode}, "/tv/Show/Season 01/Show - S01E05 - Part: One-thumb.jpg"},
	}
	for _, tt := range tests {
		folder := "/tv/Show"
		if tt.image.Type == "titlecard" {
			folder = "/tv/Show/Season 01"
		}
		vars := nameTemplateVars(show, tt.image, "", episodePath)
		if got := templatedPath(tt.template, folder, "", vars, ".jpg"); got != tt.want {
			t.Errorf("%s = %q, want %q", tt.image.Type, got, tt.want)
		}
	}
}

// Each type uses its own name, and season 0 uses the Specials names
func TestNameTemplate(t *testing.T) {
	saved := config.Current.Images.SaveImagesLocally.NameTemplates
	t.Cleanup(func() { config.Current.Images.SaveImagesLocally.NameTemplates = saved })
	config.Current.Images.SaveImagesLocally.NameTemplates = config.Config_ImageNameTemplates{SpecialSeasonBackdrop: "specials-art"}

	zero, one := 0, 1
	tests := []struct {
		image              models.ImageFile
		template, standard string
	}{
		{models.ImageFile{Type: "thumb"}, "thumb", "thumb"},
		{models.ImageFile{Type: "season_poster", SeasonNumber: &one}, "season{{SeasonNumber}}-poster", "season{{SeasonNumber}}-poster"},
		{models.ImageFile{Type: "season_poster", SeasonNumber: &zero}, "season-specials-poster", "season-specials-poster"},
		{models.ImageFile{Type: "season_backdrop", SeasonNumber: &one}, "season{{SeasonNumber}}-backdrop", "season{{SeasonNumber}}-backdrop"},
		// A Specials name of its own is used, with the standard one to fall back on
		{models.ImageFile{Type: "season_backdrop", SeasonNumber: &zero}, "specials-art", "season-specials-backdrop"},
	}
	for _, tt := range tests {
		if template, standard := nameTemplate(tt.image); template != tt.template || standard != tt.standard {
			t.Errorf("%s season %v = %q, %q, want %q, %q", tt.image.Type, tt.image.SeasonNumber, template, standard, tt.template, tt.standard)
		}
	}
}

func TestCollectionImagePath(t *testing.T) {
	vars := collectionNameTemplateVars(models.CollectionItem{Title: "Star Wars: The Saga", TMDB_ID: "10", LibraryTitle: "4K Movies"}, "3")
	for _, tc := range []struct{ template, want string }{
		{"{{LibraryTitle}}/{{Title}}/collection-poster", "/images/4K Movies/Star Wars The Saga/collection-poster.jpg"},
		// A leading / is the same, collections are always placed from Path
		{"/collections/{{TMDBID}}-{{LibraryID}}", "/images/collections/10-3.jpg"},
	} {
		if got := templatedPath(tc.template, "/images", "/images", vars, ".jpg"); got != tc.want {
			t.Errorf("%s = %q, want %q", tc.template, got, tc.want)
		}
	}
}

func TestCollectionFoldersUseServerTitle(t *testing.T) {
	previous, background := config.Current, runInBackground
	t.Cleanup(func() { config.Current, runInBackground = previous, background })
	runInBackground = func(fn func()) { fn() }
	root := t.TempDir()
	config.Current = config.DefaultConfig()
	config.Current.UserPreferences.StripCollectionSuffix = true
	config.Current.Images.SaveImagesLocally.Path = root
	config.Current.Images.SaveImagesLocally.NameTemplates.CollectionPoster = "{{Title}}/collection-poster"

	for _, tc := range []struct{ title, folder string }{
		{config.NewCollectionTitle("Spirit Collection"), "Spirit"},
		{"Existing Collection", "Existing Collection"},
	} {
		collection := models.CollectionItem{Title: tc.title, LibraryTitle: "Movies"}
		image := models.ImageFile{Type: "collection_poster"}
		if err := SaveCollectionImageLocally(t.Context(), collection, image, []byte("poster"), "image/jpeg"); err.Message != "" {
			t.Fatal(err.Message)
		}
		if _, err := os.Stat(filepath.Join(root, tc.folder, "collection-poster.jpg")); err != nil {
			t.Fatal(err)
		}
	}
}

func TestLibraryFolderName(t *testing.T) {
	for _, tc := range []struct {
		name     string
		paths    []string
		itemPath string
		want     string
	}{
		{"one folder", []string{"/data/media/4kmovies"}, "", "4kmovies"},
		{"the folder the item is in", []string{"/data/movies", "/data/media/4kmovies/"}, "/data/media/4kmovies/Dune (2021)/Dune.mkv", "4kmovies"},
		{"the first when the item is in neither", []string{"/data/movies", "/data/other"}, "/elsewhere/Dune.mkv", "movies"},
		{"a Windows path", []string{`D:\Media\4K Movies`}, "", "4K Movies"},
		{"no folders", nil, "", ""},
	} {
		if got := libraryFolderName(tc.paths, tc.itemPath); got != tc.want {
			t.Errorf("%s = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestItemFolderName(t *testing.T) {
	library := []string{"/data/media/movies", "/data/media/shows/"}
	for _, tc := range []struct {
		name, itemType, itemPath, want string
	}{
		{"a movie's folder", "movie", "/data/media/movies/Dexter - Resurrection (2025)/Dexter.mkv", "Dexter - Resurrection (2025)"},
		{"a movie right in the library folder", "movie", "/data/media/movies/Star Wars - The Clone Wars (2008).mkv", "Star Wars - The Clone Wars (2008)"},
		{"a show's folder", "show", "/data/media/shows/Star Wars - The Clone Wars (2008)", "Star Wars - The Clone Wars (2008)"},
		{"a show's folder ending in /", "show", "/data/media/shows/Severance/", "Severance"},
		{"a Windows movie path", "movie", `D:\Movies\Alien (1979)\Alien.mkv`, "Alien (1979)"},
		{"no path", "movie", "", ""},
	} {
		if got := itemFolderName(tc.itemType, tc.itemPath, library); got != tc.want {
			t.Errorf("%s = %q, want %q", tc.name, got, tc.want)
		}
	}

	// It's kept as it is on disk, unlike the title
	vars := map[string]string{"FolderName": "Dexter - Resurrection (2025)", "Title": "Dexter: Resurrection", "LibraryTitle": "Movies"}
	if got := templatedPath("/{{LibraryTitle}}/media/{{FolderName}}/poster", "/media", "/kometa", vars, ".jpg"); got != "/kometa/Movies/media/Dexter - Resurrection (2025)/poster.jpg" {
		t.Errorf("Kometa path = %q", got)
	}
}
