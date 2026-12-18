package autodownload

import (
	"aura/config"
	"aura/database"
	"aura/logging"
	"aura/models"
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// The auto download check end to end, with MediUX faked and a test database, nothing is downloaded

var (
	sharedOld = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	sharedNew = time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
)

// sharedCheck is one item's saved sets, what MediUX has for each set now, and the favorite creators
type sharedCheck struct {
	item      models.MediaItem
	sets      []models.DBPosterSetDetail
	mediux    map[string][]models.ImageFile
	favorites []string
}

// sharedImage is an image of the item, modified on the given date
func sharedImage(item models.MediaItem, id, imageType string, modified time.Time) models.ImageFile {
	return models.ImageFile{ID: id, Type: imageType, ItemTMDB_ID: item.TMDB_ID, Modified: modified}
}

func sharedSet(id, creator, setType string, types models.SelectedTypes, images ...models.ImageFile) models.DBPosterSetDetail {
	return models.DBPosterSetDetail{
		PosterSet:      models.PosterSet{BaseSetInfo: models.BaseSetInfo{ID: id, Title: id, Type: setType, Creator: creator}, Images: images},
		SelectedTypes:  types,
		AutoDownload:   true,
		LastDownloaded: sharedOld.AddDate(0, 0, 1),
	}
}

func sharedShow() models.MediaItem {
	return models.MediaItem{TMDB_ID: "52814", LibraryTitle: "Series", RatingKey: "1", Type: "show", Title: "Halo", Year: 2022,
		Series: &models.MediaItemSeries{Location: "/tv/Halo", Seasons: []models.MediaItemSeason{{SeasonNumber: 1, RatingKey: "s1",
			Episodes: []models.MediaItemEpisode{{SeasonNumber: 1, EpisodeNumber: 1, RatingKey: "e1", File: models.MediaItemFile{Path: "/tv/Halo/S01E01.mkv"}}}}}}}
}

func sharedMovie() models.MediaItem {
	return models.MediaItem{TMDB_ID: "603", LibraryTitle: "Movies", RatingKey: "2", Type: "movie", Title: "The Matrix", Year: 1999,
		Movie: &models.MediaItemMovie{File: models.MediaItemFile{Path: "/movies/The Matrix.mkv"}}}
}

// openSharedCheck saves the sets in a test database and fakes MediUX and the followed creators
func openSharedCheck(t *testing.T, c sharedCheck) context.Context {
	t.Helper()
	t.Setenv(config.DatabasePathEnv, filepath.Join(t.TempDir(), "check.db"))
	previousDB := database.Client
	previousShow, previousMovie, previousFollowing := getShowSetByID, getMovieSetByID, getFollowing
	previousPrefs := config.Current.UserPreferences
	t.Cleanup(func() {
		database.Close(context.Background())
		database.Client = previousDB
		getShowSetByID, getMovieSetByID, getFollowing = previousShow, previousMovie, previousFollowing
		config.Current.UserPreferences = previousPrefs
	})
	ctx := testContext()
	if _, Err := database.Init(ctx); Err.Message != "" {
		t.Fatal(Err.Message)
	}

	fetch := func(setType string) func(context.Context, string, string, string) (models.SetRef, map[string]models.IncludedItem, logging.LogErrorInfo) {
		return func(_ context.Context, setID, _, _ string) (models.SetRef, map[string]models.IncludedItem, logging.LogErrorInfo) {
			images, ok := c.mediux[setID]
			if !ok {
				return models.SetRef{}, nil, logging.LogErrorInfo{Message: "set " + setID + " isn't faked"}
			}
			return models.SetRef{PosterSet: models.PosterSet{BaseSetInfo: models.BaseSetInfo{ID: setID, Type: setType}, Images: images}}, nil, logging.LogErrorInfo{}
		}
	}
	getShowSetByID = fetch("show")
	fetchMovie := fetch("movie")
	getMovieSetByID = func(ctx context.Context, setID, _, library, edition string) (models.SetRef, map[string]models.IncludedItem, logging.LogErrorInfo) {
		return fetchMovie(ctx, setID, library, edition)
	}
	getFollowing = func(context.Context) ([]models.MediuxCreatorInfo, logging.LogErrorInfo) {
		return nil, logging.LogErrorInfo{}
	}
	config.Current.UserPreferences.FavoriteCreators = c.favorites
	config.Current.UserPreferences.FavoriteCreatorsByType = nil

	if Err := database.UpsertSavedItem(ctx, models.DBSavedItem{MediaItem: c.item, PosterSets: c.sets}); Err.Message != "" {
		t.Fatal(Err.Message)
	}
	return ctx
}

// runSharedCheck runs the check, then saves the queued sets as the Download Queue does once their images are downloaded.
// It returns the check's result, the images queued by set, and each saved set's types afterwards.
func runSharedCheck(t *testing.T, ctx context.Context, item models.MediaItem) (AutoDownloadResult, map[string][]string, map[string][]string) {
	t.Helper()
	saved, found, Err := latestSavedItem(ctx, item)
	if Err.Message != "" || !found {
		t.Fatalf("saved item found=%v %s", found, Err.Message)
	}
	result, updates := checkSets(ctx, item, saved)
	if result.OverallResult == "error" {
		t.Fatalf("check failed: %s %+v", result.OverallMessage, result.Sets)
	}

	queued := map[string][]string{}
	for i, update := range updates {
		for _, image := range update.OnlyImages {
			queued[update.ID] = append(queued[update.ID], image.Type)
		}
		updates[i].LastDownloaded = sharedNew.AddDate(0, 0, 1)
	}
	if len(updates) > 0 {
		if Err := database.UpsertSavedItem(ctx, models.DBSavedItem{MediaItem: item, PosterSets: updates}); Err.Message != "" {
			t.Fatal(Err.Message)
		}
	}

	_, _, sets, Err := database.CheckIfMediaItemExists(ctx, item.TMDB_ID, item.LibraryTitle, item.Edition)
	if Err.Message != "" {
		t.Fatal(Err.Message)
	}
	after := map[string][]string{}
	for _, set := range sets {
		after[set.ID] = set.SelectedTypes.Names()
	}
	return result, queued, after
}

func wantShared(t *testing.T, what string, got, want map[string][]string) {
	t.Helper()
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("%s = %v, want %v", what, got, want)
	}
}

// setResult is the set's result and reason
func setResult(result AutoDownloadResult, setID string) string {
	for _, set := range result.Sets {
		if set.ID == setID {
			return set.Result + "|" + set.Reason
		}
	}
	return ""
}

func setReason(result AutoDownloadResult, setID string) string {
	for _, set := range result.Sets {
		if set.ID == setID {
			return set.Reason
		}
	}
	return ""
}

// The images are already on MediUX. They become available together when the library changes.
func TestSharedTypesWhenLibraryCatchesUp(t *testing.T) {
	show := sharedShow()
	makeSet := func(id string) models.DBPosterSetDetail {
		poster := sharedImage(show, id+"-poster", "season_poster", sharedOld)
		poster.SeasonNumber = new(2)
		card := sharedImage(show, id+"-card", "titlecard", sharedOld)
		card.SeasonNumber, card.EpisodeNumber = new(1), new(2)
		return sharedSet(id, id, "show", models.SelectedTypes{SeasonPoster: true, Titlecard: true}, poster, card)
	}
	a, b := makeSet("a"), makeSet("b")
	ctx := openSharedCheck(t, sharedCheck{item: show, sets: []models.DBPosterSetDetail{a, b}, favorites: []string{"b"},
		mediux: map[string][]models.ImageFile{"a": a.Images, "b": b.Images}})
	config.Current.UserPreferences.FavoriteCreatorsByType = map[string][]string{"titlecard": {"a"}}

	_, queued, after := runSharedCheck(t, ctx, show)
	wantShared(t, "still waiting", queued, map[string][]string{})
	wantShared(t, "shared", after, map[string][]string{"a": {"season_poster", "titlecard"}, "b": {"season_poster", "titlecard"}})

	show.Series.Seasons[0].Episodes = append(show.Series.Seasons[0].Episodes, models.MediaItemEpisode{SeasonNumber: 1, EpisodeNumber: 2, RatingKey: "e2"})
	show.Series.Seasons = append(show.Series.Seasons, models.MediaItemSeason{SeasonNumber: 2, RatingKey: "s2"})
	_, queued, after = runSharedCheck(t, ctx, show)
	want := map[string][]string{"a": {"titlecard"}, "b": {"season_poster"}}
	wantShared(t, "queued once per type", queued, want)
	wantShared(t, "saved", after, want)
	_, queued, after = runSharedCheck(t, ctx, show)
	wantShared(t, "next check", queued, map[string][]string{})
	wantShared(t, "still saved", after, want)
}

// Halo: both sets wait on a logo, the one that gets it downloads it and keeps it
func TestCheckOneWaitingSetGetsTheType(t *testing.T) {
	show := sharedShow()
	a := sharedSet("a", "alpha", "show", models.SelectedTypes{Poster: true, Logo: true}, sharedImage(show, "a-poster", "poster", sharedOld))
	b := sharedSet("b", "bravo", "show", models.SelectedTypes{Backdrop: true, Logo: true}, sharedImage(show, "b-backdrop", "backdrop", sharedOld))
	ctx := openSharedCheck(t, sharedCheck{item: show, sets: []models.DBPosterSetDetail{a, b}, mediux: map[string][]models.ImageFile{
		"a": {sharedImage(show, "a-poster", "poster", sharedOld), sharedImage(show, "a-logo", "logo", sharedNew)},
		"b": {sharedImage(show, "b-backdrop", "backdrop", sharedOld)},
	}})

	_, queued, after := runSharedCheck(t, ctx, show)
	wantShared(t, "queued", queued, map[string][]string{"a": {"logo"}})
	wantShared(t, "saved", after, map[string][]string{"a": {"poster", "logo"}, "b": {"backdrop"}})
}

// Both get a logo in the same check: the favorite creator's set keeps it, the other still downloads its new poster
func TestCheckBothSetsGetTheTypeFavoriteWins(t *testing.T) {
	show := sharedShow()
	a := sharedSet("a", "alpha", "show", models.SelectedTypes{Poster: true, Logo: true}, sharedImage(show, "a-poster", "poster", sharedOld))
	b := sharedSet("b", "bravo", "show", models.SelectedTypes{Backdrop: true, Logo: true}, sharedImage(show, "b-backdrop", "backdrop", sharedOld))
	ctx := openSharedCheck(t, sharedCheck{item: show, sets: []models.DBPosterSetDetail{a, b}, favorites: []string{"bravo"}, mediux: map[string][]models.ImageFile{
		"a": {sharedImage(show, "a-poster", "poster", sharedNew), sharedImage(show, "a-logo", "logo", sharedNew)},
		"b": {sharedImage(show, "b-backdrop", "backdrop", sharedOld), sharedImage(show, "b-logo", "logo", sharedNew)},
	}})

	result, queued, after := runSharedCheck(t, ctx, show)
	wantShared(t, "queued", queued, map[string][]string{"a": {"poster"}, "b": {"logo"}})
	wantShared(t, "saved", after, map[string][]string{"a": {"poster"}, "b": {"backdrop", "logo"}})
	// Set a still downloads its poster, and its result no longer counts the logo
	if got, want := setResult(result, "a"), "success|1 images queued to download\nImage Updated: Poster\nLogo went to set b by bravo, it got one in the same check"; got != want {
		t.Errorf("set a's result = %q, want %q", got, want)
	}
}

// Without a favorite, the earlier saved set keeps it, and the other set with nothing else new isn't queued
func TestCheckBothSetsGetTheTypeEarlierWins(t *testing.T) {
	show := sharedShow()
	a := sharedSet("a", "alpha", "show", models.SelectedTypes{Poster: true, Logo: true}, sharedImage(show, "a-poster", "poster", sharedOld))
	b := sharedSet("b", "bravo", "show", models.SelectedTypes{Backdrop: true, Logo: true}, sharedImage(show, "b-backdrop", "backdrop", sharedOld))
	ctx := openSharedCheck(t, sharedCheck{item: show, sets: []models.DBPosterSetDetail{a, b}, mediux: map[string][]models.ImageFile{
		"a": {sharedImage(show, "a-poster", "poster", sharedOld), sharedImage(show, "a-logo", "logo", sharedNew)},
		"b": {sharedImage(show, "b-backdrop", "backdrop", sharedOld), sharedImage(show, "b-logo", "logo", sharedNew)},
	}})

	result, queued, after := runSharedCheck(t, ctx, show)
	wantShared(t, "queued", queued, map[string][]string{"a": {"logo"}})
	wantShared(t, "saved", after, map[string][]string{"a": {"poster", "logo"}, "b": {"backdrop"}})
	// Set b has nothing left to download, so it's skipped
	if got, want := setResult(result, "b"), "skipped|No images to download\nLogo went to set a by alpha, it got one in the same check"; got != want {
		t.Errorf("set b's result = %q, want %q", got, want)
	}
	if result.OverallResult != "success" || result.OverallMessage != "1 sets were successful, 1 sets were skipped" {
		t.Errorf("overall = %s %q", result.OverallResult, result.OverallMessage)
	}
}

// A new poster for one set doesn't take the logo both still wait on
func TestCheckOtherImageKeepsTheTypeShared(t *testing.T) {
	show := sharedShow()
	a := sharedSet("a", "alpha", "show", models.SelectedTypes{Poster: true, Logo: true}, sharedImage(show, "a-poster", "poster", sharedOld))
	b := sharedSet("b", "bravo", "show", models.SelectedTypes{Backdrop: true, Logo: true}, sharedImage(show, "b-backdrop", "backdrop", sharedOld))
	ctx := openSharedCheck(t, sharedCheck{item: show, sets: []models.DBPosterSetDetail{a, b}, mediux: map[string][]models.ImageFile{
		"a": {sharedImage(show, "a-poster", "poster", sharedNew)},
		"b": {sharedImage(show, "b-backdrop", "backdrop", sharedOld)},
	}})

	_, queued, after := runSharedCheck(t, ctx, show)
	wantShared(t, "queued", queued, map[string][]string{"a": {"poster"}})
	wantShared(t, "saved", after, map[string][]string{"a": {"poster", "logo"}, "b": {"backdrop", "logo"}})
}

// A set that waited only on the logo has nothing left once another set gets it, so it's removed
func TestCheckSetLeftWithNoTypesIsRemoved(t *testing.T) {
	show := sharedShow()
	a := sharedSet("a", "alpha", "show", models.SelectedTypes{Poster: true, Logo: true}, sharedImage(show, "a-poster", "poster", sharedOld))
	b := sharedSet("b", "bravo", "show", models.SelectedTypes{Logo: true}, sharedImage(show, "b-backdrop", "backdrop", sharedOld))
	ctx := openSharedCheck(t, sharedCheck{item: show, sets: []models.DBPosterSetDetail{a, b}, mediux: map[string][]models.ImageFile{
		"a": {sharedImage(show, "a-poster", "poster", sharedOld), sharedImage(show, "a-logo", "logo", sharedNew)},
		"b": {sharedImage(show, "b-backdrop", "backdrop", sharedOld)},
	}})

	_, queued, after := runSharedCheck(t, ctx, show)
	wantShared(t, "queued", queued, map[string][]string{"a": {"logo"}})
	wantShared(t, "saved", after, map[string][]string{"a": {"poster", "logo"}})
}

// One set, as before: an updated image and a new image are queued, and the types stay
func TestCheckSingleSetUnchanged(t *testing.T) {
	show := sharedShow()
	a := sharedSet("a", "alpha", "show", models.SelectedTypes{Poster: true, Backdrop: true, Logo: true},
		sharedImage(show, "a-poster", "poster", sharedOld), sharedImage(show, "a-logo", "logo", sharedOld))
	ctx := openSharedCheck(t, sharedCheck{item: show, sets: []models.DBPosterSetDetail{a}, mediux: map[string][]models.ImageFile{
		"a": {sharedImage(show, "a-poster", "poster", sharedNew), sharedImage(show, "a-logo", "logo", sharedOld), sharedImage(show, "a-backdrop", "backdrop", sharedNew)},
	}})

	result, queued, after := runSharedCheck(t, ctx, show)
	for types := range queued {
		slices.Sort(queued[types])
	}
	wantShared(t, "queued", queued, map[string][]string{"a": {"backdrop", "poster"}})
	wantShared(t, "saved", after, map[string][]string{"a": {"poster", "backdrop", "logo"}})
	if reason := setReason(result, "a"); strings.Contains(reason, "went to set") {
		t.Errorf("set a's reason = %q, nothing was shared", reason)
	}
}

// Movies take the same path
func TestCheckMovieOneWaitingSetGetsTheType(t *testing.T) {
	movie := sharedMovie()
	a := sharedSet("a", "alpha", "movie", models.SelectedTypes{Poster: true, Logo: true}, sharedImage(movie, "a-poster", "poster", sharedOld))
	b := sharedSet("b", "bravo", "movie", models.SelectedTypes{Backdrop: true, Logo: true}, sharedImage(movie, "b-backdrop", "backdrop", sharedOld))
	ctx := openSharedCheck(t, sharedCheck{item: movie, sets: []models.DBPosterSetDetail{a, b}, favorites: []string{"alpha"}, mediux: map[string][]models.ImageFile{
		"a": {sharedImage(movie, "a-poster", "poster", sharedOld), sharedImage(movie, "a-logo", "logo", sharedNew)},
		"b": {sharedImage(movie, "b-backdrop", "backdrop", sharedOld), sharedImage(movie, "b-logo", "logo", sharedNew)},
	}})

	_, queued, after := runSharedCheck(t, ctx, movie)
	wantShared(t, "queued", queued, map[string][]string{"a": {"logo"}})
	wantShared(t, "saved", after, map[string][]string{"a": {"poster", "logo"}, "b": {"backdrop"}})
}
