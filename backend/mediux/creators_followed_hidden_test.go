package mediux

import (
	"aura/config"
	"aura/database"
	"aura/logging"
	"aura/models"
	"context"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestSavedCreatorsSurviveMediuxSignOut(t *testing.T) {
	ctx := testContext()
	t.Setenv(config.DatabasePathEnv, filepath.Join(t.TempDir(), "creators.db"))
	previousDB, previousFetch := database.Client, fetchFollowingHide
	t.Cleanup(func() {
		database.Close(ctx)
		database.Client, fetchFollowingHide = previousDB, previousFetch
		clearFollowedAndHidden()
	})
	if _, Err := database.Init(ctx); Err.Message != "" {
		t.Fatal(Err.Message)
	}
	saveAccount := func(userID string, reconnect bool) {
		t.Helper()
		if Err := database.SaveMediuxConnection(ctx, database.MediuxConnection{UserID: userID, NeedsReconnect: reconnect}); Err.Message != "" {
			t.Fatal(Err.Message)
		}
	}
	wantCreators := func(want []models.MediuxCreatorInfo) {
		t.Helper()
		clearFollowedAndHidden() // Simulate a restart with only the database to rely on.
		got, Err := GetFollowedAndHiddenCreators(testContext())
		if Err.Message != "" || !slices.Equal(got, want) {
			t.Fatalf("got %+v, %s, want %+v", got, Err.Message, want)
		}
	}

	list := []models.MediuxCreatorInfo{{ID: "1", Username: "Liked", Follow: true}, {ID: "2", Username: "Hidden", Hide: true}}
	saveAccount("viewer", false)
	fetchFollowingHide = func(context.Context) ([]models.MediuxCreatorInfo, logging.LogErrorInfo) {
		return list, logging.LogErrorInfo{}
	}
	wantCreators(list)

	// A partial response must never replace the complete list.
	fetchFollowingHide = func(ctx context.Context) ([]models.MediuxCreatorInfo, logging.LogErrorInfo) {
		_, action := logging.AddSubActionToContext(ctx, "Fetching second page", logging.LevelDebug)
		action.SetError("MediUX signed aura out", "", nil)
		return list[:1], *action.Error
	}
	wantCreators(list)
	saveAccount("viewer", true)
	fetchFollowingHide = previousFetch
	wantCreators(list)

	// A successful sync after reconnecting can clear both lists.
	saveAccount("viewer", false)
	fetchFollowingHide = func(context.Context) ([]models.MediuxCreatorInfo, logging.LogErrorInfo) {
		return []models.MediuxCreatorInfo{}, logging.LogErrorInfo{}
	}
	wantCreators(nil)
	saveAccount("viewer", true)
	fetchFollowingHide = previousFetch
	wantCreators(nil)

	if Err := database.SaveMediuxRelationships(ctx, list); Err.Message != "" {
		t.Fatal(Err.Message)
	}
	saveAccount("someone-else", true)
	wantCreators(nil)
}

func TestFollowedAndHiddenCreatorsAreKept(t *testing.T) {
	calls := 0
	previousFetch := fetchFollowingHide
	t.Cleanup(func() {
		fetchFollowingHide = previousFetch
		clearFollowedAndHidden()
	})
	fetchFollowingHide = func(ctx context.Context) ([]models.MediuxCreatorInfo, logging.LogErrorInfo) {
		calls++
		return []models.MediuxCreatorInfo{{Username: "creator", Follow: true}}, logging.LogErrorInfo{}
	}
	ctx := context.Background()

	for range 3 {
		if creators, Err := GetFollowedAndHiddenCreators(ctx); Err.Message != "" || len(creators) != 1 {
			t.Fatalf("creators = %+v, %s", creators, Err.Message)
		}
	}
	if calls != 1 {
		t.Errorf("MediUX was asked %d times, want once", calls)
	}

	// Signing in or out gets the list again
	clearFollowedAndHidden()
	_, _ = GetFollowedAndHiddenCreators(ctx)
	if calls != 2 {
		t.Errorf("after signing in MediUX was asked %d times, want twice", calls)
	}

	// An old list is got again
	followHideFetched = time.Now().Add(-followHideMaxAge - time.Second)
	_, _ = GetFollowedAndHiddenCreators(ctx)
	if calls != 3 {
		t.Errorf("after the list got old MediUX was asked %d times, want 3", calls)
	}
}

func TestSetCreatorRelationship(t *testing.T) {
	fake := &fakeAccount{relationships: []string{
		`{"data":[{"kind":"follow","target":{"id":"c3","username":"OldName","avatar":null}},{"kind":"hide","target":{"id":"c2","username":"Hidden","avatar":null}}],"meta":{"limit":100,"nextCursor":null}}`,
	}}
	fake.connection = &database.MediuxConnection{UserID: "u1", Username: "Viewer", Scopes: "relationships:read offline_access",
		AccessToken: "access-2", AccessExpires: time.Now().Add(time.Hour), RefreshToken: "refresh-1"}
	useFakeAccount(t, fake)

	// Without the permission MediUX isn't asked
	if _, Err := SetCreatorRelationship(testContext(), "Hidden", RelationshipFollow); Err.Message == "" || len(fake.changes) != 0 {
		t.Fatalf("Err = %q, changes = %v, want refused", Err.Message, fake.changes)
	}
	fake.connection.Scopes = "relationships:read relationships:manage offline_access"
	if _, Err := SetCreatorRelationship(testContext(), "Hidden", "block"); Err.Message == "" || len(fake.changes) != 0 {
		t.Fatalf("Err = %q, changes = %v, want an unknown relationship refused", Err.Message, fake.changes)
	}

	if _, Err := GetFollowedAndHiddenCreators(testContext()); Err.Message != "" {
		t.Fatal(Err.Message)
	}
	// The same creator under a new name replaces the old entry
	creators, Err := SetCreatorRelationship(testContext(), "NewName", RelationshipHide)
	if Err.Message != "" {
		t.Fatal(Err.Message)
	}
	want := []models.MediuxCreatorInfo{{ID: "c3", Username: "NewName", Avatar: "a3", Hide: true}, {ID: "c2", Username: "Hidden", Hide: true}}
	if !slices.Equal(creators, want) {
		t.Errorf("creators = %+v, want %+v", creators, want)
	}
	// Any letter case clears it, and the list is kept without asking MediUX again
	if _, Err = SetCreatorRelationship(testContext(), "hidden", RelationshipNone); Err.Message != "" {
		t.Fatal(Err.Message)
	}
	if creators, _ = GetFollowedAndHiddenCreators(testContext()); !slices.Equal(creators, want[:1]) {
		t.Errorf("creators = %+v, want %+v", creators, want[:1])
	}
	wantChanges := []string{`PUT /relationships/NewName {"kind":"hide"}`, "DELETE /relationships/hidden "}
	if !slices.Equal(fake.changes, wantChanges) {
		t.Errorf("changes = %q, want %q", fake.changes, wantChanges)
	}

	// The daily follow limit doesn't stop other MediUX requests, and the list stays the same
	fake.followLimit = true
	if _, Err = SetCreatorRelationship(testContext(), "Someone", RelationshipFollow); Err.Message == "" {
		t.Error("want the daily limit's error")
	}
	if until := PausedUntil(); !until.IsZero() {
		t.Errorf("paused until %s, want no pause", until)
	}
	if creators, _ = GetFollowedAndHiddenCreators(testContext()); !slices.Equal(creators, want[:1]) {
		t.Errorf("creators = %+v, want them unchanged", creators)
	}
}
