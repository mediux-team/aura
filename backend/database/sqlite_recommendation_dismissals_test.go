package database

import (
	"testing"
	"time"
)

func TestRecommendationDismissals(t *testing.T) {
	db := openTestMediaDB(t)
	previousClient := Client
	t.Cleanup(func() { Client = previousClient })
	Client = db
	ctx := testContext()

	matrix := ItemKey{TMDB_ID: "603", LibraryTitle: "Movies"}
	updated := time.Date(2026, 12, 5, 10, 30, 0, 0, time.UTC)
	for _, dismissal := range []RecommendationDismissal{
		{ItemKey: matrix, SetID: "a"},
		{ItemKey: matrix, SetID: "b", UntilUpdated: &updated},
		{ItemKey: ItemKey{TMDB_ID: "603", LibraryTitle: "Movies 4K"}},
		// Dismissing again replaces it
		{ItemKey: matrix, SetID: "a"},
	} {
		if Err := DismissRecommendation(ctx, dismissal); Err.Message != "" {
			t.Fatal(Err.Message)
		}
	}
	list, Err := ListRecommendationDismissals(ctx)
	if Err.Message != "" || len(list) != 3 {
		t.Fatalf("dismissals = %+v %s, want 3", list, Err.Message)
	}
	for _, d := range list {
		switch {
		case d.SetID == "a" && d.UntilUpdated != nil:
			t.Errorf("set a = %+v, want it dismissed for good", d)
		case d.SetID == "b" && (d.UntilUpdated == nil || !d.UntilUpdated.Equal(updated)):
			t.Errorf("set b until %v, want %v", d.UntilUpdated, updated)
		case d.SetID == "" && d.LibraryTitle != "Movies 4K":
			t.Errorf("item dismissal = %+v", d)
		}
	}

	// Dismissing and restoring the whole item leaves its individual dismissals in place.
	if Err := DismissRecommendation(ctx, RecommendationDismissal{ItemKey: matrix}); Err.Message != "" {
		t.Fatal(Err.Message)
	}
	if Err := RestoreRecommendation(ctx, matrix, ""); Err.Message != "" {
		t.Fatal(Err.Message)
	}
	restored, Err := ListRecommendationDismissals(ctx)
	if Err.Message != "" || len(restored) != len(list) {
		t.Fatalf("after restoring the item = %+v %s, want the original dismissals", restored, Err.Message)
	}
	for _, d := range restored {
		if d.ItemKey == matrix && d.SetID == "" {
			t.Error("item is still dismissed after restoring it")
		}
	}
	if Err := RestoreRecommendation(ctx, matrix, "a"); Err.Message != "" {
		t.Fatal(Err.Message)
	}
	if list, _ := ListRecommendationDismissals(ctx); len(list) != 2 {
		t.Errorf("after restoring = %+v, want 2", list)
	}
}
