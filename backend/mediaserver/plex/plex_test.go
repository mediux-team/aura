package plex

import (
	"aura/cache"
	"aura/config"
	"aura/logging"
	"aura/mediaserver/artwork"
	"aura/mediux"
	"aura/models"
	"context"
	"image/png"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

func testContext() context.Context {
	ctx, ld := logging.CreateLoggingContext(context.Background(), "test")
	return logging.WithCurrentAction(ctx, ld.AddAction("test", logging.LevelInfo))
}

func num(n int) *int { return &n }

// fakePlex is a Plex server with a Movies library. It records the requests that change something.
type fakePlex struct {
	mu      sync.Mutex
	changes []string
	tokens  []string
}

func newFakePlex(t *testing.T) (*fakePlex, *Plex) {
	t.Helper()
	f := &fakePlex{}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		f.record(r, false)
		_, _ = w.Write([]byte(`{"MediaContainer":{"version":"1.40","friendlyName":"Home Plex"}}`))
	})
	mux.HandleFunc("GET /library/sections/all", func(w http.ResponseWriter, r *http.Request) {
		f.record(r, false)
		_, _ = w.Write([]byte(`{"MediaContainer":{"Directory":[
			{"key":"1","type":"movie","title":"Movies","Location":[{"path":"/data/movies"}]},
			{"key":"2","type":"artist","title":"Music"}]}}`))
	})
	mux.HandleFunc("GET /library/sections/1/all", func(w http.ResponseWriter, r *http.Request) {
		f.record(r, false)
		_, _ = w.Write([]byte(`{"MediaContainer":{"title1":"Movies","totalSize":2,"Metadata":[
			{"ratingKey":"100","type":"movie","title":"Movie","year":2020,"guid":"plex://movie/1",
			 "Guid":[{"id":"imdb://tt1"},{"id":"tmdb://603"}],"Media":[{"Part":[{"file":"/data/movies/Movie.mkv","size":10}]}]},
			{"ratingKey":"101","type":"movie","title":"No TMDB","Media":[{"Part":[{"file":"/data/movies/Other.mkv"}]}]}]}}`))
	})
	mux.HandleFunc("PUT /library/sections/{id}/all", func(w http.ResponseWriter, r *http.Request) {
		f.record(r, true)
	})
	mux.HandleFunc("POST /library/metadata/{key}/{type}", func(w http.ResponseWriter, r *http.Request) {
		f.record(r, true)
	})
	mux.HandleFunc("PUT /:/rate", func(w http.ResponseWriter, r *http.Request) {
		f.record(r, true)
	})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	// Not the main media server, so nothing is saved locally or in the main cache
	previous := config.Current
	t.Cleanup(func() { config.Current = previous })
	config.Current.MainMediaServer = "main"
	return f, &Plex{Config: config.Config_MediaServer{ID: "other", Type: "Plex", URL: server.URL, ApiToken: "plex-token"}}
}

func (f *fakePlex) record(r *http.Request, change bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.tokens = append(f.tokens, r.Header.Get("X-Plex-Token"))
	if change {
		f.changes = append(f.changes, r.Method+" "+r.URL.Path+"?"+r.URL.RawQuery)
	}
}

func TestPlexConnectionAndLibraries(t *testing.T) {
	fake, p := newFakePlex(t)

	ok, name, version, Err := p.TestConnection(testContext(), p.Config)
	if !ok || name != "Home Plex" || version != "1.40" || Err.Message != "" {
		t.Errorf("TestConnection = %v, %q, %q, %s", ok, name, version, Err.Message)
	}

	sections, Err := p.GetLibrarySections(testContext(), p.Config)
	if Err.Message != "" || len(sections) != 1 || sections[0].Title != "Movies" || sections[0].ID != "1" || sections[0].Paths[0] != "/data/movies" {
		t.Errorf("GetLibrarySections = %+v, %s (only movie and show libraries)", sections, Err.Message)
	}

	items, total, fetched, Err := p.GetLibrarySectionItems(testContext(), sections[0], "0", "")
	if Err.Message != "" || len(items) != 1 || total != 2 || fetched != 2 {
		t.Fatalf("GetLibrarySectionItems = %d items, total %d, fetched %d, %s (the item without a TMDB ID is skipped, but still counted)", len(items), total, fetched, Err.Message)
	}
	if item := items[0]; item.TMDB_ID != "603" || item.RatingKey != "100" || item.LibraryTitle != "Movies" || item.Movie == nil || item.Movie.File.Path != "/data/movies/Movie.mkv" {
		t.Errorf("item = %+v", item)
	}

	for _, token := range fake.tokens {
		if token != "plex-token" {
			t.Fatalf("every request should send the Plex token, got %q", token)
		}
	}
}

func TestPlexApplyImageAndRate(t *testing.T) {
	fake, p := newFakePlex(t)
	show := &models.MediaItem{Type: "show", Title: "Show", RatingKey: "200", Series: &models.MediaItemSeries{Seasons: []models.MediaItemSeason{
		{SeasonNumber: 1, RatingKey: "201", Episodes: []models.MediaItemEpisode{{SeasonNumber: 1, EpisodeNumber: 2, RatingKey: "203"}}},
	}}}

	images := []models.ImageFile{
		{ID: "poster", Type: "poster", Extension: "png"},
		{ID: "backdrop", Type: "backdrop", Extension: "png"},
		{ID: "season", Type: "season_poster", SeasonNumber: num(1), Extension: "png"},
		{ID: "card", Type: "titlecard", SeasonNumber: num(1), EpisodeNumber: num(2), Extension: "png"},
	}
	for _, image := range images {
		if Err := p.DownloadApplyImageToMediaItem(testContext(), show, artwork.New(image)); Err.Message != "" {
			t.Fatalf("applying the %s: %s", image.Type, Err.Message)
		}
	}
	// A season the show doesn't have can't be applied
	if Err := p.DownloadApplyImageToMediaItem(testContext(), show, artwork.New(models.ImageFile{ID: "x", Type: "season_poster", SeasonNumber: num(9), Extension: "png"})); Err.Message == "" {
		t.Error("an image for a missing season should fail")
	}

	if Err := p.RateMediaItem(testContext(), &models.MediaItem{RatingKey: "100"}, 8); Err.Message != "" {
		t.Fatalf("RateMediaItem: %s", Err.Message)
	}

	want := []string{
		"POST /library/metadata/200/posters?url=",
		"POST /library/metadata/200/arts?url=",
		"POST /library/metadata/201/posters?url=",
		"POST /library/metadata/203/posters?url=",
		"PUT /:/rate?identifier=com.plexapp.plugins.library&key=100&rating=8.0",
	}
	if len(fake.changes) != len(want) {
		t.Fatalf("changes = %v, want %v", fake.changes, want)
	}
	for i, change := range fake.changes {
		if !strings.HasPrefix(change, want[i]) {
			t.Errorf("change %d = %q, want it to start with %q", i, change, want[i])
		}
	}
	// The image is applied from its MediUX URL
	if !strings.Contains(fake.changes[0], "url=https%3A%2F%2Fimg.mediux.io%2Fassets%2Foriginal%2Fposter.png") {
		t.Errorf("the poster should be applied from MediUX, got %q", fake.changes[0])
	}
}

func TestPlexLogoAndSquareArt(t *testing.T) {
	fake, p := newFakePlex(t)
	// The optimized Download Quality sends JPGs, but a logo keeps its own file for the transparency
	config.Current.Mediux.DownloadQuality = "optimized"
	show := &models.MediaItem{Type: "show", Title: "I Kill the Bear", RatingKey: "200", Series: &models.MediaItemSeries{}}

	images := []models.ImageFile{
		{ID: "logo", Type: "logo", Extension: "png"},
		{ID: "square", Type: "square_art", Extension: "webp"},
		{ID: "webplogo", Type: "logo", Extension: "webp"},
	}
	for _, image := range images {
		if Err := p.DownloadApplyImageToMediaItem(testContext(), show, artwork.New(image)); Err.Message != "" {
			t.Fatalf("applying the %s: %s", image.Type, Err.Message)
		}
	}
	collection := &models.CollectionItem{Title: "300 Collection", RatingKey: "300"}
	for _, image := range []models.ImageFile{{ID: "clogo", Type: "collection_logo", Extension: "png"}, {ID: "csquare", Type: "collection_square_art", Extension: "png"}} {
		if Err := p.ApplyCollectionImage(testContext(), collection, artwork.New(image)); Err.Message != "" {
			t.Fatalf("applying the %s: %s", image.Type, Err.Message)
		}
	}

	// The WebP logo keeps its transparency, even with optimized quality.
	want := []string{
		"POST /library/metadata/200/clearLogos?url=https%3A%2F%2Fimg.mediux.io%2Fassets%2Foriginal%2Flogo.png",
		"POST /library/metadata/200/squareArts?url=" + url.QueryEscape(mediux.JPGImageURL(images[1])),
		"POST /library/metadata/200/clearLogos?url=https%3A%2F%2Fimg.mediux.io%2Fassets%2Foriginal%2Fwebplogo.webp",
		"POST /library/metadata/300/clearLogos?url=https%3A%2F%2Fimg.mediux.io%2Fassets%2Foriginal%2Fclogo.png",
		"POST /library/metadata/300/squareArts?url=" + url.QueryEscape(mediux.JPGImageURL(models.ImageFile{ID: "csquare"})),
	}
	if !slices.Equal(fake.changes, want) {
		t.Errorf("changes = %q\nwant %q", fake.changes, want)
	}
}

// The current images come from Plex's own names for them
func TestPlexItemImages(t *testing.T) {
	var asked string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = r.URL.Query().Get("url")
		_, _ = w.Write([]byte("image"))
	}))
	t.Cleanup(server.Close)
	p := &Plex{Config: config.Config_MediaServer{Type: "Plex", URL: server.URL}}
	show := &models.MediaItem{Type: "show", RatingKey: "200"}

	for _, tt := range [][3]string{
		{"200", "poster", "/library/metadata/200/poster/"},
		{"200", "square_art", "/library/metadata/200/squareArt/"},
		{"200", "logo", "/library/metadata/200/clearLogo/"},
		{"201", "backdrop", "/library/metadata/201/art/"},
		{"203", "thumb", "/library/metadata/203/thumb/"},
	} {
		data, Err := p.GetMediaItemImage(testContext(), show, tt[0], tt[1])
		if Err.Message != "" || string(data) != "image" || !strings.HasPrefix(asked, tt[2]) {
			t.Errorf("%s of %s asked for %q, want %s: %s", tt[1], tt[0], asked, tt[2], Err.Message)
		}
	}
}

func TestMissingJPGUploadedToPlexAsPNG(t *testing.T) {
	previous := config.Current.Mediux.DownloadQuality
	config.Current.Mediux.DownloadQuality = "optimized"
	t.Cleanup(func() { config.Current.Mediux.DownloadQuality = previous })

	data, err := os.ReadFile("../artwork/testdata/alpha.avif")
	if err != nil {
		t.Fatal(err)
	}
	source := artwork.New(models.ImageFile{ID: "asset", Type: "poster", Extension: "avif"})
	source.Fetch = func(context.Context, models.ImageFile, mediux.ImageQuality, string) (mediux.DownloadedImage, logging.LogErrorInfo) {
		return mediux.DownloadedImage{Data: data, ContentType: "image/avif", Quality: mediux.ImageQualityOriginal}, logging.LogErrorInfo{}
	}

	var attempts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if attempts.Add(1) == 1 {
			if r.URL.Query().Get("url") != mediux.JPGImageURL(source.File) {
				t.Errorf("expected JPG URL, got %s", r.URL)
			}
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if r.URL.Query().Has("url") || r.Header.Get("Content-Type") != "image/png" {
			t.Errorf("expected a PNG upload without a URL, got %s %s", r.URL, r.Header.Get("Content-Type"))
		}
		if _, err := png.Decode(r.Body); err != nil {
			t.Errorf("invalid PNG body: %v", err)
		}
	}))
	defer server.Close()
	p := Plex{Config: config.Config_MediaServer{Type: "Plex", URL: server.URL}}
	if failure := p.applyArtwork(testContext(), "200", source); failure.Message != "" || attempts.Load() != 2 {
		t.Fatalf("attempts = %d, error = %s", attempts.Load(), failure.Message)
	}
}

func TestPlexImageKind(t *testing.T) {
	for imageType, want := range map[string]string{
		"poster": "poster", "season_poster": "poster", "titlecard": "poster", "collection_poster": "poster",
		"backdrop": "art", "season_backdrop": "art", "collection_backdrop": "art",
		"logo": "clearLogo", "collection_logo": "clearLogo",
		"square_art": "squareArt", "collection_square_art": "squareArt",
	} {
		if got := plexImageKind(imageType, false); got != want {
			t.Errorf("plexImageKind(%s) = %q, want %q", imageType, got, want)
		}
		if got := plexImageKind(imageType, true); got != want+"s" {
			t.Errorf("plural plexImageKind(%s) = %q", imageType, got)
		}
	}
}

func TestAddPlexHeaders(t *testing.T) {
	headers := AddPlexHeaders(config.Config_MediaServer{ApiToken: "abc"}, map[string]string{})
	if headers["X-Plex-Token"] != "abc" || headers["Accept"] != "application/json" || headers["X-Plex-Product"] != "aura" {
		t.Errorf("headers = %v", headers)
	}
}

func TestPlexEpisodesWithoutAFile(t *testing.T) {
	// An episode without media is skipped instead of failing the whole show
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"MediaContainer":{"Metadata":[
			{"ratingKey":"e1","parentIndex":1,"index":1,"Media":[{"Part":[{"file":"/tv/Show/S01E01.mkv","size":5,"duration":7}]}]},
			{"ratingKey":"e2","parentIndex":1,"index":2},
			{"ratingKey":"e3","parentIndex":1,"index":3,"Media":[{"Part":[]}]}
		]}}`))
	}))
	t.Cleanup(server.Close)

	item := models.MediaItem{RatingKey: "show", Title: "Show"}
	if Err := fetchSeasonsAndEpisodesForShow(testContext(), config.Config_MediaServer{Type: "Plex", URL: server.URL}, &item); Err.Message != "" {
		t.Fatalf("fetchSeasonsAndEpisodesForShow: %s", Err.Message)
	}
	if len(item.Series.Seasons) != 1 || len(item.Series.Seasons[0].Episodes) != 1 {
		t.Fatalf("seasons = %+v, want only episode e1", item.Series.Seasons)
	}
	if file := item.Series.Seasons[0].Episodes[0].File; file != (models.MediaItemFile{Path: "/tv/Show/S01E01.mkv", Size: 5, Duration: 7}) {
		t.Errorf("file = %+v", file)
	}

	// A movie without media has an empty file
	if file := firstFile(nil); file != (models.MediaItemFile{}) {
		t.Errorf("firstFile(nil) = %+v", file)
	}
}

func TestPlexShowCounts(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"MediaContainer":{"title1":"TV Shows","totalSize":1,"Metadata":[
			{"ratingKey":"200","type":"show","title":"Show","year":2020,"childCount":3,"leafCount":24,"guid":"plex://show/1","Guid":[{"id":"tmdb://1399"}]}]}}`))
	}))
	t.Cleanup(server.Close)
	previous := config.Current
	t.Cleanup(func() { config.Current = previous })
	config.Current.MainMediaServer = "main"
	p := &Plex{Config: config.Config_MediaServer{ID: "other", Type: "Plex", URL: server.URL}}

	// The library listing has each show's seasons and episodes
	section := models.LibrarySection{LibrarySectionBase: models.LibrarySectionBase{ID: "2", Title: "TV Shows", Type: "show"}}
	items, _, _, Err := p.GetLibrarySectionItems(testContext(), section, "0", "")
	if Err.Message != "" || len(items) != 1 || items[0].SeasonCount != 3 || items[0].EpisodeCount != 24 || items[0].Series != nil {
		t.Fatalf("items = %+v, %s", items, Err.Message)
	}
}

func TestPlexTwoTMDBIDs(t *testing.T) {
	// The library listing and the item details use the same TMDB ID, the first one
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"MediaContainer":{"title1":"Movies","totalSize":1,"Metadata":[
			{"ratingKey":"72804","type":"movie","title":"Reign of the Supermen","year":2019,"librarySectionTitle":"Movies","guid":"plex://movie/1",
			 "Guid":[{"id":"imdb://tt7167686"},{"id":"tmdb://487672"},{"id":"tmdb://630656"},{"id":"tvdb://591"}],
			 "Media":[{"Part":[{"file":"/data/movies/Movie.mkv","size":10}]}]}]}}`))
	}))
	t.Cleanup(server.Close)
	previous := config.Current
	t.Cleanup(func() { config.Current = previous })
	config.Current.MainMediaServer = "main"
	p := &Plex{Config: config.Config_MediaServer{ID: "other", Type: "Plex", URL: server.URL}}

	section := models.LibrarySection{LibrarySectionBase: models.LibrarySectionBase{ID: "1", Title: "Movies", Type: "movie"}}
	items, _, _, Err := p.GetLibrarySectionItems(testContext(), section, "0", "")
	if Err.Message != "" || len(items) != 1 || items[0].TMDB_ID != "487672" {
		t.Fatalf("GetLibrarySectionItems = %+v, %s, want TMDB ID 487672", items, Err.Message)
	}

	item := models.MediaItem{RatingKey: "72804"}
	if found, Err := p.GetMediaItemDetails(testContext(), &item); !found || Err.Message != "" || item.TMDB_ID != items[0].TMDB_ID {
		t.Fatalf("GetMediaItemDetails = %v, TMDB ID %q, %s, want the same as the library listing", found, item.TMDB_ID, Err.Message)
	}
}

// The library cache loaded from the database has no library IDs, the Download Queue can start before Plex's are loaded
func TestLabelsBeforeLibraryIDsAreLoaded(t *testing.T) {
	fake, p := newFakePlex(t)
	config.Current.LabelsAndTags = config.Config_LabelsAndTags{
		Applications: []config.Config_LabelsAndTagsProvider{{Application: "Plex", Enabled: true, Remove: []string{"Overlay"}}},
	}
	store := cache.ServerLibraryStore("other")
	store.ClearAllSections()
	t.Cleanup(store.ClearAllSections)
	store.UpdateSection(&models.LibrarySection{LibrarySectionBase: models.LibrarySectionBase{Title: "Movies"}})

	item := models.MediaItem{RatingKey: "100", Type: "movie", Title: "Movie", LibraryTitle: "Movies", TMDB_ID: "603"}
	if Err := p.AddLabelToMediaItem(testContext(), item, models.SelectedTypes{}, []models.ImageFile{{Type: "poster"}}); Err.Message != "" {
		t.Fatal(Err.Message)
	}
	if len(fake.changes) != 1 || !strings.HasPrefix(fake.changes[0], "PUT /library/sections/1/all?") || !strings.Contains(fake.changes[0], "Overlay") {
		t.Fatalf("changes = %q, want the Overlay label removed in library 1", fake.changes)
	}

	// A library that isn't on the server is skipped
	item.LibraryTitle = "Gone"
	_ = p.AddLabelToMediaItem(testContext(), item, models.SelectedTypes{}, []models.ImageFile{{Type: "poster"}})
	if len(fake.changes) != 1 {
		t.Errorf("changes = %q, want none for a missing library", fake.changes[1:])
	}
}

func TestRemovedLabelsKeepsOverlayWithoutAPoster(t *testing.T) {
	remove := []string{"Overlay", "4K"}
	if got := removedLabels(remove, false); !slices.Equal(got, []string{"4K"}) {
		t.Errorf("without a poster = %v, want Overlay kept", got)
	}
	if got := removedLabels(remove, true); !slices.Equal(got, remove) {
		t.Errorf("with a poster = %v", got)
	}
	if !slices.Equal(remove, []string{"Overlay", "4K"}) {
		t.Error("the setting's list should not change")
	}
}

func TestItemPosterApplied(t *testing.T) {
	item := models.MediaItem{TMDB_ID: "10", Type: "show"}
	tests := []struct {
		name    string
		applied []models.ImageFile
		want    bool
	}{
		{"titlecards only", []models.ImageFile{{Type: "titlecard", ItemTMDB_ID: "10"}}, false},
		{"nothing applied", nil, false},
		{"backdrop and season poster", []models.ImageFile{{Type: "backdrop"}, {Type: "season_poster", ItemTMDB_ID: "10"}}, false},
		{"the item's poster", []models.ImageFile{{Type: "titlecard"}, {Type: "poster", ItemTMDB_ID: "10"}}, true},
		{"another movie's poster in a collection set", []models.ImageFile{{Type: "poster", ItemTMDB_ID: "11"}}, false},
	}
	for _, tt := range tests {
		if got := itemPosterApplied(item, tt.applied); got != tt.want {
			t.Errorf("%s: itemPosterApplied = %v, want %v", tt.name, got, tt.want)
		}
	}
}

// Kometa labels each movie, show, season and episode on its own, so Overlay is removed from exactly what got a new image
func TestOverlayRemovedWhereImagesWereApplied(t *testing.T) {
	seasons := []models.MediaItemSeason{
		{RatingKey: "s0", SeasonNumber: 0, Episodes: []models.MediaItemEpisode{{RatingKey: "e0-1", SeasonNumber: 0, EpisodeNumber: 1}}},
		{RatingKey: "s1", SeasonNumber: 1, Episodes: []models.MediaItemEpisode{
			{RatingKey: "e1-1", SeasonNumber: 1, EpisodeNumber: 1}, {RatingKey: "e1-2", SeasonNumber: 1, EpisodeNumber: 2},
		}},
	}
	show := models.MediaItem{RatingKey: "100", Type: "show", Title: "Show", LibraryTitle: "Shows", TMDB_ID: "10", Series: &models.MediaItemSeries{Seasons: seasons}}
	unloaded := show
	unloaded.Series = nil

	poster := models.ImageFile{Type: "poster", ItemTMDB_ID: "10"}
	season0 := models.ImageFile{Type: "season_poster", SeasonNumber: num(0)}
	season1 := models.ImageFile{Type: "season_poster", SeasonNumber: num(1)}
	card1 := models.ImageFile{Type: "titlecard", SeasonNumber: num(1), EpisodeNumber: num(1)}
	card2 := models.ImageFile{Type: "titlecard", SeasonNumber: num(1), EpisodeNumber: num(2)}

	tests := []struct {
		name    string
		item    models.MediaItem
		remove  []string
		applied []models.ImageFile
		want    []string // type, IDs and removed labels of each request
	}{
		{"titlecards leave the show's label", show, []string{"Overlay"}, []models.ImageFile{card1, card2, card1}, []string{"4 e1-1,e1-2 Overlay"}},
		{"season posters", show, []string{"Overlay"}, []models.ImageFile{season0, season1}, []string{"3 s0,s1 Overlay"}},
		{"everything", show, []string{"4K", "Overlay"}, []models.ImageFile{poster, season1, card2}, []string{"3 s1 Overlay", "4 e1-2 Overlay", "2 100 4K,Overlay"}},
		{"poster only", show, []string{"Overlay"}, []models.ImageFile{poster}, []string{"2 100 Overlay"}},
		{"backdrops have no overlays", show, []string{"Overlay"}, []models.ImageFile{{Type: "backdrop"}, {Type: "season_backdrop", SeasonNumber: num(1)}}, nil},
		{"no images", show, []string{"Overlay"}, nil, nil},
		{"other labels are only on the show", show, []string{"4K"}, []models.ImageFile{season1, card1}, []string{"2 100 4K"}},
		{"an episode Plex doesn't have", show, []string{"Overlay"}, []models.ImageFile{{Type: "titlecard", SeasonNumber: num(1), EpisodeNumber: num(9)}}, nil},
		{"seasons not loaded", unloaded, []string{"Overlay"}, []models.ImageFile{season1, card1}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake, p := newFakePlex(t)
			config.Current.LabelsAndTags = config.Config_LabelsAndTags{
				Applications: []config.Config_LabelsAndTagsProvider{{Application: "Plex", Enabled: true, Remove: tt.remove}},
			}
			store := cache.ServerLibraryStore("other")
			t.Cleanup(store.ClearAllSections)
			store.UpdateSection(&models.LibrarySection{LibrarySectionBase: models.LibrarySectionBase{ID: "2", Title: "Shows"}})

			if Err := p.AddLabelToMediaItem(testContext(), tt.item, models.SelectedTypes{}, tt.applied); Err.Message != "" {
				t.Fatal(Err.Message)
			}
			got := []string{}
			for _, change := range fake.changes {
				address, found := strings.CutPrefix(change, "PUT /library/sections/2/all?")
				query, err := url.ParseQuery(address)
				if !found || err != nil {
					t.Fatalf("change = %q", change)
				}
				got = append(got, query.Get("type")+" "+query.Get("id")+" "+query.Get("label[].tag.tag-"))
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("requests = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestOverlayRemovedFromManyEpisodesInParts(t *testing.T) {
	fake, p := newFakePlex(t)
	season := models.MediaItemSeason{RatingKey: "s1", SeasonNumber: 1}
	applied := []models.ImageFile{}
	for i := range 250 {
		season.Episodes = append(season.Episodes, models.MediaItemEpisode{RatingKey: strconv.Itoa(1000 + i), SeasonNumber: 1, EpisodeNumber: i + 1})
		applied = append(applied, models.ImageFile{Type: "titlecard", SeasonNumber: num(1), EpisodeNumber: num(i + 1)})
	}
	show := models.MediaItem{RatingKey: "100", Type: "show", Series: &models.MediaItemSeries{Seasons: []models.MediaItemSeason{season}}}
	p.removeOverlayFromSeasonsAndEpisodes(testContext(), "2", "Overlay", show, applied)
	if len(fake.changes) != 3 {
		t.Errorf("requests = %d, want 3 for 250 episodes", len(fake.changes))
	}
}

func TestPlexShowWithoutEpisodes(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"MediaContainer":{"size":0}}`))
	}))
	t.Cleanup(server.Close)

	item := models.MediaItem{RatingKey: "show", Title: "Show"}
	if Err := fetchSeasonsAndEpisodesForShow(testContext(), config.Config_MediaServer{Type: "Plex", URL: server.URL}, &item); Err.Message != "" {
		t.Fatalf("fetchSeasonsAndEpisodesForShow: %s", Err.Message)
	}
	// The API returns [] and not null
	if item.Series.Seasons == nil || len(item.Series.Seasons) != 0 {
		t.Errorf("seasons = %#v, want an empty list", item.Series.Seasons)
	}
}
