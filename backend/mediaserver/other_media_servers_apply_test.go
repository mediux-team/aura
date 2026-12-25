package mediaserver

import (
	"aura/cache"
	"aura/config"
	"aura/database"
	"aura/logging"
	"aura/mediaserver/artwork"
	"aura/models"
	"context"
	"slices"
	"sync"
	"testing"
	"time"
)

// fakeMediaServer records what is applied, instead of calling a media server
type fakeMediaServer struct {
	MediaServerInterface
	server  config.Config_MediaServer
	calls   *[]string
	details *int
	mu      *sync.Mutex
}

func (f fakeMediaServer) record(call string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	*f.calls = append(*f.calls, f.server.ID+": "+call)
}

func (f fakeMediaServer) GetMediaItemDetails(ctx context.Context, item *models.MediaItem) (bool, logging.LogErrorInfo) {
	f.mu.Lock()
	*f.details++
	f.mu.Unlock()
	return true, logging.LogErrorInfo{}
}

func (f fakeMediaServer) DownloadApplyImageToMediaItem(ctx context.Context, item *models.MediaItem, source *artwork.Image) logging.LogErrorInfo {
	f.record("image " + item.RatingKey)
	return logging.LogErrorInfo{}
}

func (f fakeMediaServer) RateMediaItem(ctx context.Context, item *models.MediaItem, rating float64) logging.LogErrorInfo {
	f.record("rating " + item.RatingKey)
	return logging.LogErrorInfo{}
}

func (f fakeMediaServer) AddLabelToMediaItem(ctx context.Context, item models.MediaItem, selectedTypes models.SelectedTypes, applied []models.ImageFile) logging.LogErrorInfo {
	f.record("labels " + item.RatingKey)
	return logging.LogErrorInfo{}
}

func movieSection(title string, items ...models.MediaItem) *models.LibrarySection {
	return &models.LibrarySection{LibrarySectionBase: models.LibrarySectionBase{Title: title}, MediaItems: items}
}

func setupOtherMediaServersTest(t *testing.T) (calls *[]string, details *int) {
	t.Helper()
	previousConfig, previousClient := config.Current, newOtherMediaServerClient
	t.Cleanup(func() {
		config.Current, newOtherMediaServerClient = previousConfig, previousClient
		cache.KeepServerLibraryStores(nil)
		clearOtherMediaItems()
	})

	cfg := config.DefaultConfig()
	cfg.MediaServers = []config.Config_MediaServer{
		{ID: "main", Name: "Plex", Enabled: true, Type: "Plex"},
		{ID: "silo", Name: "Silo", Enabled: true, Type: "Silo", UserID: "profile",
			LibraryMap: map[string]string{"Films": "Movies", "4K": "4K Movies", "Kids": ""}},
		{ID: "plex2", Name: "Plex 2", Enabled: true, Type: "Plex", LibraryMap: map[string]string{"Movies": "Movies"}},
		{ID: "jellyfin", Name: "Jellyfin", Enabled: true, Type: "Jellyfin", LibraryMap: map[string]string{"Movies": "Movies"}},
		{ID: "paused", Name: "Paused", Enabled: false, Type: "Plex", LibraryMap: map[string]string{"Movies": "Movies"}},
	}
	cfg.MainMediaServer = "main"
	cfg.LoadMainMediaServer()
	config.Current = cfg

	cache.ServerLibraryStore("silo").UpdateSection(movieSection("Films",
		models.MediaItem{TMDB_ID: "1", Type: "movie", RatingKey: "movie-tmdb-1", LibraryTitle: "Films"},
		models.MediaItem{TMDB_ID: "5", Type: "show", RatingKey: "show-tmdb-5", LibraryTitle: "Films"},
	))
	cache.ServerLibraryStore("silo").UpdateSection(movieSection("4K",
		models.MediaItem{TMDB_ID: "2", Type: "movie", RatingKey: "movie-tmdb-2", LibraryTitle: "4K"},
	))
	cache.ServerLibraryStore("silo").UpdateSection(movieSection("Kids",
		models.MediaItem{TMDB_ID: "3", Type: "movie", RatingKey: "movie-tmdb-3", LibraryTitle: "Kids"},
	))
	cache.ServerLibraryStore("plex2").UpdateSection(movieSection("Movies",
		models.MediaItem{TMDB_ID: "1", Type: "movie", RatingKey: "999", LibraryTitle: "Movies", Edition: "Directors Cut"},
		models.MediaItem{TMDB_ID: "1", Type: "movie", RatingKey: "998", LibraryTitle: "Movies"},
	))

	calls, details = &[]string{}, new(int)
	mu := &sync.Mutex{}
	newOtherMediaServerClient = func(server *config.Config_MediaServer) (MediaServerInterface, logging.LogErrorInfo) {
		return fakeMediaServer{server: *server, calls: calls, details: details, mu: mu}, logging.LogErrorInfo{}
	}
	return calls, details
}

func applyImage(item models.MediaItem) {
	applyToOtherMediaServers(context.Background(), item, "the poster image", nil, func(ctx context.Context, _ config.Config_MediaServer, msClient MediaServerInterface, otherItem *models.MediaItem) logging.LogErrorInfo {
		return msClient.DownloadApplyImageToMediaItem(ctx, otherItem, artwork.New(models.ImageFile{Type: "poster"}))
	})
}

func TestApplyToOtherMediaServers(t *testing.T) {
	calls, details := setupOtherMediaServersTest(t)

	applyImage(models.MediaItem{TMDB_ID: "1", Type: "movie", LibraryTitle: "Movies", RatingKey: "100"})
	// Silo through its library map, Plex 2 by library title. Jellyfin isn't connected yet and Paused is turned off.
	want := []string{"plex2: image 998", "silo: image movie-tmdb-1"}
	slices.Sort(*calls)
	if !slices.Equal(*calls, want) {
		t.Errorf("calls = %v, want %v", *calls, want)
	}

	// The items found are kept, so the next image doesn't look them up again
	applyImage(models.MediaItem{TMDB_ID: "1", Type: "movie", LibraryTitle: "Movies", RatingKey: "100"})
	if *details != 2 || len(*calls) != 4 {
		t.Errorf("details lookups = %d, calls = %v, want 2 lookups and 4 calls", *details, *calls)
	}
}

func TestOtherMediaServersAreUpdatedAtTheSameTime(t *testing.T) {
	setupOtherMediaServersTest(t)
	movie := models.MediaItem{TMDB_ID: "1", Type: "movie", LibraryTitle: "Movies"}

	// Each media server waits until the other one has started
	var started sync.WaitGroup
	started.Add(2)
	both := make(chan struct{})
	go func() {
		started.Wait()
		close(both)
	}()
	applyToOtherMediaServers(context.Background(), movie, "the poster image", nil, func(_ context.Context, server config.Config_MediaServer, _ MediaServerInterface, _ *models.MediaItem) logging.LogErrorInfo {
		started.Done()
		select {
		case <-both:
		case <-time.After(5 * time.Second):
			t.Errorf("%s was updated on its own", server.Name)
		}
		return logging.LogErrorInfo{}
	})

	// A panic on one media server doesn't stop the other one
	var mu sync.Mutex
	applied := []string{}
	applyToOtherMediaServers(context.Background(), movie, "the poster image", nil, func(_ context.Context, server config.Config_MediaServer, _ MediaServerInterface, _ *models.MediaItem) logging.LogErrorInfo {
		if server.ID == "silo" {
			panic("broken")
		}
		mu.Lock()
		defer mu.Unlock()
		applied = append(applied, server.ID)
		return logging.LogErrorInfo{}
	})
	if !slices.Equal(applied, []string{"plex2"}) {
		t.Errorf("applied = %v, want plex2", applied)
	}
}

func TestApplyToOtherMediaServersEditions(t *testing.T) {
	calls, _ := setupOtherMediaServersTest(t)

	// The matching edition is used when the media server has it
	applyImage(models.MediaItem{TMDB_ID: "1", Type: "movie", LibraryTitle: "Movies", Edition: "Directors Cut"})
	// Otherwise the base item, as Silo has no editions
	applyImage(models.MediaItem{TMDB_ID: "2", Type: "movie", LibraryTitle: "4K Movies", Edition: "Imax"})

	want := []string{"plex2: image 999", "silo: image movie-tmdb-1", "silo: image movie-tmdb-2"}
	slices.Sort(*calls)
	if !slices.Equal(*calls, want) {
		t.Errorf("calls = %v, want %v", *calls, want)
	}
}

func TestApplyToOtherMediaServersNotFound(t *testing.T) {
	calls, _ := setupOtherMediaServersTest(t)

	// A show with the same TMDB ID as a movie is a different item
	applyImage(models.MediaItem{TMDB_ID: "1", Type: "show", LibraryTitle: "Movies"})
	// A library that doesn't match any library on the other media servers
	applyImage(models.MediaItem{TMDB_ID: "5", Type: "show", LibraryTitle: "Series"})
	// Kids doesn't match any main server library, so it isn't searched
	applyImage(models.MediaItem{TMDB_ID: "3", Type: "movie", LibraryTitle: ""})

	if len(*calls) != 0 {
		t.Errorf("calls = %v, want none", *calls)
	}
}

func TestRatingsAndLabelsOnOtherMediaServers(t *testing.T) {
	calls, _ := setupOtherMediaServersTest(t)
	item := models.MediaItem{TMDB_ID: "1", Type: "movie", LibraryTitle: "Movies"}

	applyToOtherMediaServers(context.Background(), item, "the rating", supportsRating, func(ctx context.Context, _ config.Config_MediaServer, msClient MediaServerInterface, otherItem *models.MediaItem) logging.LogErrorInfo {
		return msClient.RateMediaItem(ctx, otherItem, 8)
	})
	applyToOtherMediaServers(context.Background(), item, "labels", isPlex, func(ctx context.Context, _ config.Config_MediaServer, msClient MediaServerInterface, otherItem *models.MediaItem) logging.LogErrorInfo {
		return msClient.AddLabelToMediaItem(ctx, *otherItem, models.SelectedTypes{}, nil)
	})

	// Ratings on Plex and Silo, labels on Plex only
	want := []string{"plex2: labels 998", "plex2: rating 998", "silo: rating movie-tmdb-1"}
	slices.Sort(*calls)
	if !slices.Equal(*calls, want) {
		t.Errorf("calls = %v, want %v", *calls, want)
	}
}

// recordingImageIDServer also records the images applied
type recordingImageIDServer struct{ fakeImageIDServer }

func (f recordingImageIDServer) DownloadApplyImageToMediaItem(ctx context.Context, item *models.MediaItem, source *artwork.Image) logging.LogErrorInfo {
	return f.fakeMediaServer.DownloadApplyImageToMediaItem(ctx, item, source)
}

func TestSiloAppliesToEveryLibraryOnOtherMediaServers(t *testing.T) {
	previousMain, previousSave := newMainMediaServerClient, saveAppliedImages
	t.Cleanup(func() {
		newMainMediaServerClient, saveAppliedImages = previousMain, previousSave
		cache.LibraryStore.ClearAllSections()
	})
	one, two := 1, 2
	poster := models.ImageFile{ID: "p", Type: "poster"}
	show := func(ratingKey, library string, seasons ...int) models.MediaItem {
		item := models.MediaItem{TMDB_ID: "1", Type: "show", RatingKey: ratingKey, LibraryTitle: library, Series: &models.MediaItemSeries{}}
		for _, season := range seasons {
			item.Series.Seasons = append(item.Series.Seasons, models.MediaItemSeason{RatingKey: ratingKey + "-season", SeasonNumber: season})
		}
		return item
	}

	for _, tc := range []struct {
		name, mainType string
		image          models.ImageFile
		want           []string
		wantSaved      []string
	}{
		{"Silo", "Silo", poster,
			[]string{"main: image show-1", "plex2: image 10", "plex2: image 41", "silo2: image show-1"},
			[]string{"main 4K Series", "main Series", "plex2 4K Series", "plex2 Series", "silo2 4K Series", "silo2 Series"}},
		{"season only one library has", "Silo", models.ImageFile{ID: "s", Type: "season_poster", SeasonNumber: &two},
			[]string{"main: image show-1", "plex2: image 41", "silo2: image show-1"},
			[]string{"main 4K Series", "main Series", "plex2 4K Series", "silo2 4K Series", "silo2 Series"}},
		{"another main media server", "Jellyfin", poster,
			[]string{"main: image show-1", "plex2: image 41", "silo2: image show-1"},
			[]string{"main 4K Series", "plex2 4K Series", "silo2 4K Series", "silo2 Series"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls, details := setupOtherMediaServersTest(t)
			cfg := config.DefaultConfig()
			libraries := map[string]string{"4K Series": "4K Series", "Series": "Series"}
			cfg.MediaServers = []config.Config_MediaServer{
				{ID: "main", Name: "Main", Enabled: true, Type: tc.mainType, UserID: "user"},
				{ID: "plex2", Name: "Plex 2", Enabled: true, Type: "Plex", LibraryMap: libraries},
				{ID: "silo2", Name: "Silo 2", Enabled: true, Type: "Silo", UserID: "user", LibraryMap: libraries},
			}
			cfg.MainMediaServer = "main"
			cfg.LoadMainMediaServer()
			config.Current = cfg

			cache.LibraryStore.ClearAllSections()
			for _, library := range []string{"4K Series", "Series"} {
				cache.LibraryStore.UpdateSection(movieSection(library, show("show-1", library, one, two)))
				cache.ServerLibraryStore("silo2").UpdateSection(movieSection(library, show("show-1", library, one, two)))
			}
			cache.ServerLibraryStore("plex2").UpdateSection(movieSection("4K Series", show("41", "4K Series", one, two)))
			cache.ServerLibraryStore("plex2").UpdateSection(movieSection("Series", show("10", "Series", one)))

			reads, mu := 0, &sync.Mutex{}
			client := func(server *config.Config_MediaServer) (MediaServerInterface, logging.LogErrorInfo) {
				f := fakeMediaServer{server: *server, calls: calls, details: details, mu: mu}
				return recordingImageIDServer{fakeImageIDServer{fakeMediaServer: f, reads: &reads}}, logging.LogErrorInfo{}
			}
			newMainMediaServerClient, newOtherMediaServerClient = client, client
			saved := []string{}
			saveAppliedImages = func(_ context.Context, images []database.AppliedImage) logging.LogErrorInfo {
				mu.Lock()
				defer mu.Unlock()
				for _, image := range images {
					saved = append(saved, image.ServerID+" "+image.LibraryTitle)
				}
				return logging.LogErrorInfo{}
			}

			ApplyImages(context.Background(), context.Background(), show("show-1", "4K Series", one, two), []models.ImageFile{tc.image}, nil)
			slices.Sort(*calls)
			if !slices.Equal(*calls, tc.want) {
				t.Errorf("calls = %q, want %q", *calls, tc.want)
			}
			slices.Sort(saved)
			if !slices.Equal(saved, tc.wantSaved) {
				t.Errorf("saved = %q, want %q", saved, tc.wantSaved)
			}
		})
	}
}

// pairedServer waits in its first two images until both have started
type pairedServer struct {
	fakeMediaServer
	started *sync.WaitGroup
}

func (f pairedServer) DownloadApplyImageToMediaItem(ctx context.Context, item *models.MediaItem, source *artwork.Image) logging.LogErrorInfo {
	f.started.Done()
	both := make(chan struct{})
	go func() {
		f.started.Wait()
		close(both)
	}()
	select {
	case <-both:
		return f.fakeMediaServer.DownloadApplyImageToMediaItem(ctx, item, source)
	case <-time.After(5 * time.Second):
		return logging.LogErrorInfo{Message: "updated on its own"}
	}
}

func TestSiloLibrariesAreUpdatedAtTheSameTime(t *testing.T) {
	calls, details := setupOtherMediaServersTest(t)
	previousMain := newMainMediaServerClient
	t.Cleanup(func() {
		newMainMediaServerClient = previousMain
		cache.LibraryStore.ClearAllSections()
	})
	cfg := config.DefaultConfig()
	cfg.MediaServers = []config.Config_MediaServer{
		{ID: "main", Name: "Silo", Enabled: true, Type: "Silo", UserID: "user"},
		{ID: "plex2", Name: "Plex 2", Enabled: true, Type: "Plex", LibraryMap: map[string]string{"4K Movies": "4K Movies", "Movies": "Movies"}},
	}
	cfg.MainMediaServer = "main"
	cfg.LoadMainMediaServer()
	config.Current = cfg
	movie := models.MediaItem{TMDB_ID: "1", Type: "movie", RatingKey: "movie-1", LibraryTitle: "4K Movies"}
	for library, ratingKey := range map[string]string{"4K Movies": "41", "Movies": "10"} {
		cache.LibraryStore.UpdateSection(movieSection(library, models.MediaItem{TMDB_ID: "1", Type: "movie", RatingKey: "movie-1", LibraryTitle: library}))
		cache.ServerLibraryStore("plex2").UpdateSection(movieSection(library, models.MediaItem{TMDB_ID: "1", Type: "movie", RatingKey: ratingKey, LibraryTitle: library}))
	}
	mu, started := &sync.Mutex{}, &sync.WaitGroup{}
	started.Add(2)
	newMainMediaServerClient = func(server *config.Config_MediaServer) (MediaServerInterface, logging.LogErrorInfo) {
		return fakeMediaServer{server: *server, calls: calls, details: details, mu: mu}, logging.LogErrorInfo{}
	}
	newOtherMediaServerClient = func(server *config.Config_MediaServer) (MediaServerInterface, logging.LogErrorInfo) {
		return pairedServer{fakeMediaServer{server: *server, calls: calls, details: details, mu: mu}, started}, logging.LogErrorInfo{}
	}

	ApplyImages(context.Background(), context.Background(), movie, []models.ImageFile{{ID: "p", Type: "poster"}}, nil)
	slices.Sort(*calls)
	if want := []string{"main: image movie-1", "plex2: image 10", "plex2: image 41"}; !slices.Equal(*calls, want) {
		t.Errorf("calls = %q, want %q", *calls, want)
	}
}

func TestSiloAddsLabelsInEveryLibraryOnOtherMediaServers(t *testing.T) {
	calls, _ := setupOtherMediaServersTest(t)
	t.Cleanup(cache.LibraryStore.ClearAllSections)
	config.Current.LabelsAndTags.Applications = []config.Config_LabelsAndTagsProvider{{}}
	config.Current.MediaServer.Type = "Silo"
	movie := models.MediaItem{TMDB_ID: "1", Type: "movie", RatingKey: "movie-1", LibraryTitle: "4K Movies"}
	cache.LibraryStore.UpdateSection(movieSection("4K Movies", movie))
	movie.LibraryTitle = "Movies"
	cache.LibraryStore.UpdateSection(movieSection("Movies", movie))

	// Plex 2 only has the movie in Movies
	movie.LibraryTitle = "4K Movies"
	AddLabelToMediaItem(context.Background(), movie, models.SelectedTypes{}, nil)
	if want := []string{"plex2: labels 998"}; !slices.Equal(*calls, want) {
		t.Errorf("calls = %q, want %q", *calls, want)
	}
}
