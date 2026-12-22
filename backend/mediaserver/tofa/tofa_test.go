package tofa

import (
	"aura/cache"
	"aura/config"
	"aura/database"
	"aura/logging"
	"aura/mediaserver/artwork"
	"aura/models"
	"aura/utils/httpx"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func testContext() context.Context {
	ctx, ld := logging.CreateLoggingContext(context.Background(), "test")
	return logging.WithCurrentAction(ctx, ld.AddAction("test", logging.LevelInfo))
}

func intPtr(n int) *int { return &n }

// fakeTofa is a Tofa server with a movie library and a show library
type fakeTofa struct {
	mu            sync.Mutex
	capabilities  string
	mediaQueries  []url.Values
	detailCalls   map[string]int
	uploads       []url.Values
	uploadFile    string
	uploadType    string
	collectionPut string
}

const movieLibrary = "lib-movies"
const showLibrary = "lib-shows"

var movieDetails = map[string]string{
	"m1": `{"id":"m1","library_id":"lib-movies","media_type":"movie","title":"Dune","release_date":"2021-09-15","tmdb_id":438631,
		"imdb_id":"tt1160419","imdb_rating":8.0,"rotten_tomatoes_score":83,"content_rating":"PG-13","edition":null,
		"added_at":"2026-01-02T03:04:05Z","updated_at":"2026-02-03T04:05:06Z",
		"provider_ids":[{"provider":"imdb","provider_id":"tt1160419"},{"provider":"tmdb","provider_id":"438631"},{"provider":"tofa-connect","provider_id":"438631"}],
		"files":[{"id":"f1","file_path":"/movies/Dune (2021)/Dune.mkv","file_size":100,"duration_ms":9000}]}`,
	"m2": `{"id":"m2","library_id":"lib-movies","media_type":"movie","title":"Dune: Part Two","release_date":"2024-02-27","tmdb_id":693134,
		"edition":"Director's Cut","added_at":"2026-03-01T00:00:00Z","updated_at":"2026-03-02T00:00:00Z",
		"provider_ids":[{"provider":"tmdb","provider_id":"693134"}],"files":[]}`,
	"m3": `{"id":"m3","library_id":"lib-movies","media_type":"movie","title":"No Match","release_date":"2020-01-01","tmdb_id":null,
		"added_at":"2026-01-01T00:00:00Z","provider_ids":[],"files":[]}`,
	"s1": `{"id":"s1","library_id":"lib-shows","media_type":"tv","title":"House of the Dragon","release_date":"2022-08-21","tmdb_id":94997,
		"added_at":"2024-08-23T13:19:32Z","updated_at":"2026-12-18T21:09:35Z",
		"provider_ids":[{"provider":"tmdb","provider_id":"94997"},{"provider":"tvdb","provider_id":"371572"}],
		"seasons":[
			{"id":"season-2","season_number":2,"title":"Season 2","poster_path":"images/posters/s2.jpg","episodes":[
				{"id":"e21","episode_number":1,"title":"A Son for a Son","still_path":"images/stills/e21.jpg",
				 "files":[{"id":"f21","episode_id":"e21","file_path":"/shows/House of the Dragon (2022)/Season 02/S02E01.mkv","file_size":5,"duration_ms":60}]}]},
			{"id":"season-1","season_number":1,"title":"Season 1","poster_path":"images/posters/s1.jpg","episodes":[
				{"id":"e12","episode_number":2,"title":"The Rogue Prince","files":[{"id":"f12","file_path":"/shows/House of the Dragon (2022)/Season 01/S01E02.mkv"}]},
				{"id":"e11","episode_number":1,"title":"The Heirs of the Dragon","still_path":"images/stills/e11.jpg",
				 "files":[{"id":"f11","file_path":"/shows/House of the Dragon (2022)/Season 01/S01E01.mkv"}]},
				{"id":"e13","episode_number":3,"title":"Not downloaded","files":[]}]},
			{"id":"season-3","season_number":3,"title":"Season 3","episodes":[{"id":"e31","episode_number":1,"files":[]}]}]}`,
}

func newFakeTofa(t *testing.T) (*fakeTofa, *Tofa) {
	t.Helper()
	f := &fakeTofa{
		capabilities: `["artwork.season_posters","artwork.episode_stills","auth.api_key_metadata_scope"]`,
		detailCalls:  map[string]int{},
	}
	mux := http.NewServeMux()
	authorized := func(w http.ResponseWriter, r *http.Request) bool {
		if r.Header.Get("Authorization") != "Bearer token" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":"unauthorized","message":"Invalid API key"}`))
			return false
		}
		return true
	}
	mux.HandleFunc("GET /api/v1/system/info", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		_, _ = w.Write([]byte(`{"version":"0.15.0","api_version":3,"capabilities":` + f.capabilities + `}`))
	})
	mux.HandleFunc("GET /api/v1/users/me", func(w http.ResponseWriter, r *http.Request) {
		if authorized(w, r) {
			_, _ = w.Write([]byte(`{"id":"u1","username":"admin","is_admin":true}`))
		}
	})
	mux.HandleFunc("GET /api/v1/libraries", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`[
			{"id":"lib-movies","name":"4K Movies","media_type":"movie","paths":["/movies"]},
			{"id":"lib-shows","name":"4K Series","media_type":"tv","paths":["/shows"]},
			{"id":"lib-other","name":"Home Videos","media_type":"other","paths":["/home"]}]`))
	})
	mux.HandleFunc("GET /api/v1/media", func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		f.mu.Lock()
		f.mediaQueries = append(f.mediaQueries, query)
		f.mu.Unlock()
		if query.Get("library_id") != movieLibrary {
			_, _ = w.Write([]byte(`{"items":[],"page":1,"per_page":50,"total":0,"total_pages":1}`))
			return
		}
		// Two items a page
		items := map[string]string{
			"1": `[{"id":"m1","media_type":"movie","title":"Dune","release_date":"2021-09-15","tmdb_id":438631},
				{"id":"m2","media_type":"movie","title":"Dune: Part Two","release_date":"2024-02-27","tmdb_id":693134}]`,
			"2": `[{"id":"m3","media_type":"movie","title":"No Match","release_date":"2020-01-01","tmdb_id":null}]`,
		}[query.Get("page")]
		if items == "" {
			_, _ = w.Write([]byte(`{"items":[],"page":3,"per_page":2,"total":0,"total_pages":1}`))
			return
		}
		_, _ = w.Write([]byte(`{"items":` + items + `,"page":` + query.Get("page") + `,"per_page":2,"total":3,"total_pages":2}`))
	})
	mux.HandleFunc("GET /api/v1/media/changes", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("since_revision") == "0" {
			_, _ = w.Write([]byte(`{"latest_revision":10,"requires_full_sync":true,"changes":[]}`))
			return
		}
		_, _ = w.Write([]byte(`{"latest_revision":11,"requires_full_sync":false,"changes":[{"media_id":"m2"}]}`))
	})
	mux.HandleFunc("GET /api/v1/media/{id}", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		f.mu.Lock()
		f.detailCalls[id]++
		f.mu.Unlock()
		details, found := movieDetails[id]
		if !found {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":"not_found","message":"This title isn't on this server anymore.","code":"title_not_found"}`))
			return
		}
		_, _ = w.Write([]byte(details))
	})
	mux.HandleFunc("GET /api/v1/media/by-tmdb/{tmdb}", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("tmdb") == "438631" && r.URL.Query().Get("media_type") == "movie" {
			_, _ = w.Write([]byte(`{"media_id":"m1","files":[]}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	})
	mux.HandleFunc("POST /api/v1/media/{id}/artwork/upload", func(w http.ResponseWriter, r *http.Request) {
		if !authorized(w, r) {
			return
		}
		file, header, err := r.FormFile("file")
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		data, _ := io.ReadAll(file)
		f.mu.Lock()
		query := r.URL.Query()
		query.Set("id", r.PathValue("id"))
		f.uploads = append(f.uploads, query)
		f.uploadFile = header.Filename + ":" + string(data)
		f.uploadType = header.Header.Get("Content-Type")
		f.mu.Unlock()
		_, _ = w.Write([]byte(`{"status":"ok","path":"images/posters/upload.jpg","replaced":1}`))
	})
	mux.HandleFunc("GET /api/v1/artwork/{id}/{kind}", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(r.PathValue("id") + " " + r.PathValue("kind")))
	})
	mux.HandleFunc("GET /cache/images/{folder}/{name}", func(w http.ResponseWriter, r *http.Request) {
		if authorized(w, r) {
			_, _ = w.Write([]byte(r.PathValue("folder") + "/" + r.PathValue("name")))
		}
	})
	mux.HandleFunc("GET /api/v1/collections", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"collections":[
			{"id":"726871","kind":"franchise","name":"Dune Collection","tmdb_collection_id":726871,"poster_url":"images/cloud/dune.jpg","backdrop_url":"https://example.com/b.jpg","item_count":2},
			{"id":"empty","kind":"custom","name":"Empty","item_count":0}]}`))
	})
	mux.HandleFunc("GET /api/v1/collections/{id}", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("id") != "726871" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write([]byte(`{"id":"726871","kind":"franchise","name":"Dune Collection","overview":"Paul Atreides","tmdb_collection_id":726871,
			"poster_url":"images/cloud/dune.jpg","backdrop_url":"https://example.com/b.jpg","items":[
			{"tmdb_id":438631,"type":"movie","title":"Dune","in_library":true,"local_media_id":"m1"},
			{"tmdb_id":693134,"type":"movie","title":"Dune: Part Two","in_library":true,"local_media_id":"m2"},
			{"tmdb_id":1170608,"type":"movie","title":"Dune: Part Three","in_library":false,"local_media_id":null}]}`))
	})
	mux.HandleFunc("PUT /api/v1/collections/{id}/artwork/{kind}", func(w http.ResponseWriter, r *http.Request) {
		file, header, err := r.FormFile("file")
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		data, _ := io.ReadAll(file)
		f.mu.Lock()
		f.collectionPut = r.PathValue("id") + " " + r.PathValue("kind") + " " + header.Filename + ":" + string(data)
		f.mu.Unlock()
		_, _ = w.Write([]byte(`{"path":"images/collections/dune.jpg","width":1000,"height":1500}`))
	})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	previous := config.Current
	t.Cleanup(func() {
		config.Current = previous
		cache.LibraryStore.ClearAllSections()
		cache.CollectionsStore.ClearAllCollections()
		itemInfoStoresMu.Lock()
		delete(itemInfoStores, "tofa-test")
		itemInfoStoresMu.Unlock()
	})
	config.Current.MainMediaServer = "tofa-test"
	return f, &Tofa{Config: config.Config_MediaServer{ID: "tofa-test", Type: "Tofa", URL: server.URL + "/", ApiToken: "token"}}
}

func TestTestConnection(t *testing.T) {
	fake, tofa := newFakeTofa(t)
	ctx := httpx.WithSingleAttempt(testContext())

	ok, name, version, Err := tofa.TestConnection(ctx, tofa.Config)
	if !ok || name != "Tofa" || version != "0.15.0" || Err.Message != "" {
		t.Fatalf("TestConnection = %v %q %q %s", ok, name, version, Err.Message)
	}

	// A rejected key fails, as System Info works without one
	badKey := tofa.Config
	badKey.ApiToken = "wrong"
	if ok, _, _, Err := tofa.TestConnection(ctx, badKey); ok || !isAuthError(Err) {
		t.Errorf("a wrong key should fail as an auth error, got %v %+v", ok, Err)
	}

	// An older Tofa without season posters is turned down
	fake.mu.Lock()
	fake.capabilities = `["artwork.episode_stills"]`
	fake.mu.Unlock()
	ok, _, _, Err = tofa.TestConnection(ctx, tofa.Config)
	if ok || Err.Detail["missing_capabilities"] != "artwork.season_posters" {
		t.Errorf("missing capability = %v %+v", ok, Err)
	}
}

func TestLibrarySections(t *testing.T) {
	_, tofa := newFakeTofa(t)
	sections, Err := tofa.GetLibrarySections(testContext(), tofa.Config)
	if Err.Message != "" {
		t.Fatal(Err.Message)
	}
	// The other library is left out
	if len(sections) != 2 || sections[0].Type != "movie" || sections[1].Type != "show" || sections[1].ID != showLibrary {
		t.Errorf("sections = %+v", sections)
	}
}

func TestLibrarySectionItems(t *testing.T) {
	fake, tofa := newFakeTofa(t)
	ctx := testContext()
	section := models.LibrarySection{LibrarySectionBase: models.LibrarySectionBase{ID: movieLibrary, Title: "4K Movies", Type: "movie"}}

	items, total, fetched, Err := tofa.GetNewestLibrarySectionItems(ctx, section, "0", "2")
	if Err.Message != "" {
		t.Fatal(Err.Message)
	}
	if total != 3 || fetched != 2 || len(items) != 2 {
		t.Fatalf("total %d, fetched %d, items %+v", total, fetched, items)
	}
	query := fake.mediaQueries[0]
	if query.Get("sort") != "added" || query.Get("order") != "desc" || query.Get("page") != "1" || query.Get("per_page") != "2" {
		t.Errorf("newest first asked for %v", query)
	}

	// The dates, edition and IDs come from the details
	dune := items[0]
	if dune.RatingKey != "m1" || dune.TMDB_ID != "438631" || dune.Year != 2021 || dune.AddedAt != 1767323045 || dune.UpdatedAt != 1770091506 || dune.ContentRating != "PG-13" {
		t.Errorf("Dune = %+v", dune)
	}
	if len(dune.Guids) != 3 || dune.Guids[1].Provider != "imdb" || dune.Guids[1].Rating != "8.0" || dune.Guids[2].Provider != "rottentomatoes" || dune.Guids[2].Rating != "8.3" {
		t.Errorf("Dune guids = %+v", dune.Guids)
	}
	if items[1].Edition != "Director's Cut" {
		t.Errorf("edition = %q", items[1].Edition)
	}
	if dune.Movie != nil {
		t.Error("the library list shouldn't have the file, only the details do")
	}

	// The second page starts where the first ended, and the item without a TMDB ID is skipped
	items, _, fetched, Err = tofa.GetLibrarySectionItems(ctx, section, "2", "2")
	if Err.Message != "" || fetched != 1 || len(items) != 0 {
		t.Errorf("second page = %+v, fetched %d, %s", items, fetched, Err.Message)
	}
	query = fake.mediaQueries[1]
	if query.Get("sort") != "title" || query.Get("page") != "2" || query.Get("per_page") != "2" {
		t.Errorf("by title asked for %v", query)
	}

	// Only the item Tofa changed is asked for again
	if _, _, _, Err := tofa.GetNewestLibrarySectionItems(ctx, section, "0", "2"); Err.Message != "" {
		t.Fatal(Err.Message)
	}
	if fake.detailCalls["m1"] != 1 || fake.detailCalls["m2"] != 2 {
		t.Errorf("detail calls = %v, want m1 once and the changed m2 twice", fake.detailCalls)
	}
}

func TestPageSizeFor(t *testing.T) {
	tests := []struct{ start, limit, want int }{
		{0, 500, 200},
		{0, 20, 20},
		{500, 500, 100},
		{400, 500, 200},
		{2, 2, 2},
		{7, 500, 1},
	}
	for _, tt := range tests {
		if got := pageSizeFor(tt.start, tt.limit); got != tt.want {
			t.Errorf("pageSizeFor(%d, %d) = %d, want %d", tt.start, tt.limit, got, tt.want)
		}
	}
}

func TestMediaItemDetails(t *testing.T) {
	_, tofa := newFakeTofa(t)
	ctx := testContext()

	show := &models.MediaItem{RatingKey: "s1", TMDB_ID: "94997", LibraryTitle: "4K Series", Type: "show"}
	found, Err := tofa.GetMediaItemDetails(ctx, show)
	if !found || Err.Message != "" {
		t.Fatal(Err.Message)
	}
	series := show.Series
	// Seasons and episodes in order, without the ones that have no files
	if series == nil || len(series.Seasons) != 2 || series.SeasonCount != 2 || series.EpisodeCount != 3 {
		t.Fatalf("series = %+v", series)
	}
	first := series.Seasons[0]
	if first.RatingKey != "season-1" || first.SeasonNumber != 1 || len(first.Episodes) != 2 || first.Episodes[0].RatingKey != "e11" || first.Episodes[1].RatingKey != "e12" {
		t.Errorf("season 1 = %+v", first)
	}
	if series.Location != "/shows/House of the Dragon (2022)" {
		t.Errorf("location = %q", series.Location)
	}
	if len(show.Guids) != 2 || show.Guids[1].Provider != "tvdb" {
		t.Errorf("guids = %+v", show.Guids)
	}

	// A movie Tofa gave a new ID is found again by its TMDB ID
	cache.LibraryStore.UpdateSection(&models.LibrarySection{LibrarySectionBase: models.LibrarySectionBase{ID: movieLibrary, Title: "4K Movies", Type: "movie"}})
	movie := &models.MediaItem{RatingKey: "gone", TMDB_ID: "438631", LibraryTitle: "4K Movies", Type: "movie"}
	found, Err = tofa.GetMediaItemDetails(ctx, movie)
	if !found || Err.Message != "" {
		t.Fatal(Err.Message)
	}
	if movie.RatingKey != "m1" || movie.Movie == nil || movie.Movie.File.Path != "/movies/Dune (2021)/Dune.mkv" || movie.Movie.File.Duration != 9000 {
		t.Errorf("movie = %+v %+v", movie, movie.Movie)
	}

	// The edition has to match too, so the Director's Cut is looked for in the library
	cut := &models.MediaItem{RatingKey: "gone", TMDB_ID: "693134", Edition: "Director's Cut", LibraryTitle: "4K Movies", Type: "movie"}
	if found, Err := tofa.GetMediaItemDetails(ctx, cut); !found || cut.RatingKey != "m2" {
		t.Errorf("Director's Cut = %v %q %s", found, cut.RatingKey, Err.Message)
	}

	// Links go to the Tofa web app
	if link, _ := tofa.ItemPageURL(ctx, *movie); link != strings.TrimSuffix(tofa.Config.URL, "/")+"/media/m1" {
		t.Errorf("item link = %q", link)
	}
}

func TestMediaItemImages(t *testing.T) {
	_, tofa := newFakeTofa(t)
	ctx := testContext()
	show := &models.MediaItem{RatingKey: "s1", TMDB_ID: "94997", LibraryTitle: "4K Series", Type: "show"}

	tests := []struct{ ratingKey, imageType, want string }{
		{"s1", "poster", "s1 poster"},
		{"", "logo", "s1 logo"},
		{"season-1", "poster", "posters/s1.jpg"},
		{"e21", "poster", "stills/e21.jpg"},
		{"e21", "thumb", "stills/e21.jpg"},
	}
	for _, tt := range tests {
		data, Err := tofa.GetMediaItemImage(ctx, show, tt.ratingKey, tt.imageType)
		if Err.Message != "" || string(data) != tt.want {
			t.Errorf("image %s %s = %q, %s", tt.ratingKey, tt.imageType, data, Err.Message)
		}
	}
	// An episode without a still, a thumb, square art and season backdrops aren't on Tofa
	for _, tt := range [][2]string{{"e12", "poster"}, {"s1", "thumb"}, {"s1", "square_art"}, {"season-1", "backdrop"}} {
		if _, Err := tofa.GetMediaItemImage(ctx, show, tt[0], tt[1]); Err.Message == "" {
			t.Errorf("image %v should say it isn't there", tt)
		}
	}
}

func TestUploadImage(t *testing.T) {
	fake, tofa := newFakeTofa(t)
	ctx := testContext()
	show := models.MediaItem{RatingKey: "s1", TMDB_ID: "94997", LibraryTitle: "4K Series", Type: "show"}
	show.Series = seriesFromMedia(TofaMedia{Seasons: []TofaSeason{{ID: "season-1", SeasonNumber: 1, Episodes: []TofaEpisode{
		{ID: "e11", EpisodeNumber: 1, Files: []TofaMediaFile{{FilePath: "/shows/a.mkv"}}},
	}}}})

	tests := []struct {
		image models.ImageFile
		want  map[string]string
	}{
		{models.ImageFile{ID: "a", Type: "poster"}, map[string]string{"type": "poster"}},
		{models.ImageFile{ID: "b", Type: "logo"}, map[string]string{"type": "logo"}},
		{models.ImageFile{ID: "c", Type: "season_poster", SeasonNumber: intPtr(1)}, map[string]string{"type": "poster", "season_number": "1"}},
		{models.ImageFile{ID: "d", Type: "titlecard", SeasonNumber: intPtr(1), EpisodeNumber: intPtr(1)}, map[string]string{"type": "still", "episode_id": "e11"}},
	}
	for i, tt := range tests {
		if Err := uploadImage(ctx, tofa.Config, show, tt.image, []byte("image"), "image/webp"); Err.Message != "" {
			t.Fatalf("%s: %s", tt.image.Type, Err.Message)
		}
		got := fake.uploads[i]
		if got.Get("id") != "s1" || got.Get("replace") != "true" {
			t.Errorf("%s went to %v", tt.image.Type, got)
		}
		for key, value := range tt.want {
			if got.Get(key) != value {
				t.Errorf("%s: %s = %q, want %q", tt.image.Type, key, got.Get(key), value)
			}
		}
	}
	if fake.uploadFile != "d.webp:image" || fake.uploadType != "image/webp" {
		t.Errorf("uploaded %q as %q", fake.uploadFile, fake.uploadType)
	}

	// A titlecard for an episode Tofa doesn't have isn't sent
	missing := models.ImageFile{ID: "e", Type: "titlecard", SeasonNumber: intPtr(1), EpisodeNumber: intPtr(9)}
	if Err := uploadImage(ctx, tofa.Config, show, missing, []byte("image"), "image/jpeg"); Err.Message == "" || len(fake.uploads) != len(tests) {
		t.Errorf("a missing episode should fail without sending, got %s", Err.Message)
	}

	// Tofa has no season backdrops, so it isn't sent
	if Err := tofa.DownloadApplyImageToMediaItem(ctx, &show, artwork.New(models.ImageFile{ID: "f", Type: "season_backdrop", SeasonNumber: intPtr(1)})); Err.Message != "" || len(fake.uploads) != len(tests) {
		t.Errorf("a season backdrop should be skipped, got %s", Err.Message)
	}
}

func TestCollections(t *testing.T) {
	fake, tofa := newFakeTofa(t)
	ctx := testContext()
	movies := models.LibrarySection{LibrarySectionBase: models.LibrarySectionBase{ID: movieLibrary, Title: "4K Movies", Type: "movie"},
		MediaItems: []models.MediaItem{
			{RatingKey: "m1", TMDB_ID: "438631", Type: "movie", Title: "Dune", LibraryTitle: "4K Movies"},
			{RatingKey: "m2", TMDB_ID: "693134", Type: "movie", Title: "Dune: Part Two", LibraryTitle: "4K Movies"},
		}}
	cache.LibraryStore.UpdateSection(&movies)

	collections, Err := tofa.GetMovieCollections(ctx, movies)
	if Err.Message != "" {
		t.Fatal(Err.Message)
	}
	if len(collections) != 1 || collections[0].RatingKey != "726871" || collections[0].TMDB_ID != "726871" || collections[0].ChildCount != 2 || collections[0].Summary != "Paul Atreides" {
		t.Fatalf("collections = %+v", collections)
	}
	// It's only in the library with its movies
	shows := models.LibrarySection{LibrarySectionBase: models.LibrarySectionBase{ID: "lib-other-movies", Title: "Movies", Type: "movie"}}
	if others, _ := tofa.GetMovieCollections(ctx, shows); len(others) != 0 {
		t.Errorf("another library got %+v", others)
	}

	collection := collections[0]
	if Err := tofa.GetMovieCollectionChildrenItems(ctx, &collection); Err.Message != "" || len(collection.MediaItems) != 2 {
		t.Errorf("children = %+v, %s", collection.MediaItems, Err.Message)
	}
	if poster, Err := tofa.GetCollectionItemImage(ctx, &collection, "poster"); Err.Message != "" || string(poster) != "cloud/dune.jpg" {
		t.Errorf("poster = %q, %s", poster, Err.Message)
	}
	// An image on another site isn't asked for with the key
	if _, Err := tofa.GetCollectionItemImage(ctx, &collection, "backdrop"); Err.Message == "" {
		t.Error("the backdrop on another site should say it isn't there")
	}
	// Collection logos aren't on Tofa
	if Err := tofa.ApplyCollectionImage(ctx, &collection, artwork.New(models.ImageFile{ID: "x", Type: "collection_logo"})); Err.Message != "" || fake.collectionPut != "" {
		t.Errorf("a collection logo should be skipped, got %q %s", fake.collectionPut, Err.Message)
	}
	if _, Err := tofa.CreateMovieCollection(ctx, movies, "New", "1", "", nil); Err.Message == "" {
		t.Error("creating a collection should say it isn't supported")
	}
}

func TestMainLibrary(t *testing.T) {
	if got := mainLibrary(map[string][]string{"b": {"1", "2"}, "a": {"3"}}); got != "b" {
		t.Errorf("mainLibrary = %q, want the one with most movies", got)
	}
	if got := mainLibrary(map[string][]string{"b": {"1"}, "a": {"3"}}); got != "a" {
		t.Errorf("mainLibrary = %q, want the first by ID when tied", got)
	}
	if got := mainLibrary(nil); got != "" {
		t.Errorf("mainLibrary(nil) = %q", got)
	}
}

func TestShowFolder(t *testing.T) {
	tests := map[string]string{
		"/shows/Show (2020)/Season 01/S01E01.mkv": "/shows/Show (2020)",
		"/shows/Show (2020)/Specials/S00E01.mkv":  "/shows/Show (2020)",
		"/shows/Show (2020)/S01E01.mkv":           "/shows/Show (2020)",
		"":                                        "",
	}
	for episodePath, want := range tests {
		if got := showFolder(episodePath); got != want {
			t.Errorf("showFolder(%q) = %q, want %q", episodePath, got, want)
		}
	}
}

// After a restart, the saved items are used and only the item Tofa changed is asked for again
func TestItemInfoAfterRestart(t *testing.T) {
	t.Setenv(config.DatabasePathEnv, filepath.Join(t.TempDir(), "tofa.db"))
	previousDB := database.Client
	t.Cleanup(func() {
		database.Close(context.Background())
		database.Client = previousDB
	})
	ctx := testContext()
	if _, Err := database.Init(ctx); Err.Message != "" {
		t.Fatal(Err.Message)
	}
	fake, tofa := newFakeTofa(t)
	section := models.LibrarySection{LibrarySectionBase: models.LibrarySectionBase{ID: movieLibrary, Title: "4K Movies", Type: "movie"}}

	if _, _, _, Err := tofa.GetNewestLibrarySectionItems(ctx, section, "0", "2"); Err.Message != "" {
		t.Fatal(Err.Message)
	}
	revision, saved, Err := database.GetTofaItems(ctx, "tofa-test")
	if Err.Message != "" || revision != 10 || len(saved) != 2 {
		t.Fatalf("saved revision %d, items %+v, %s", revision, saved, Err.Message)
	}

	// A restart forgets what's in memory
	itemInfoStoresMu.Lock()
	delete(itemInfoStores, "tofa-test")
	itemInfoStoresMu.Unlock()

	items, _, _, Err := tofa.GetNewestLibrarySectionItems(ctx, section, "0", "2")
	if Err.Message != "" {
		t.Fatal(Err.Message)
	}
	if fake.detailCalls["m1"] != 1 || fake.detailCalls["m2"] != 2 {
		t.Errorf("detail calls = %v, want m1 once and the changed m2 twice", fake.detailCalls)
	}
	dune := items[0]
	if dune.AddedAt != 1767323045 || dune.ContentRating != "PG-13" || len(dune.Guids) != 3 || dune.Guids[1].Rating != "8.0" || dune.Guids[2].Rating != "8.3" {
		t.Errorf("Dune from the database = %+v", dune)
	}
	if revision, saved, _ := database.GetTofaItems(ctx, "tofa-test"); revision != 11 || len(saved) != 2 {
		t.Errorf("saved revision %d, %d items, want 11 and 2", revision, len(saved))
	}
}
