package database

import (
	"aura/models"
	"testing"
)

func TestAppliedImages(t *testing.T) {
	db := openTestMediaDB(t)
	previousClient := Client
	Client = db
	t.Cleanup(func() { Client = previousClient })
	ctx := testContext()

	// Creating the table twice is safe, as a migration can run again
	for range 2 {
		if Err := CreateAppliedImagesTable(ctx); Err.Message != "" {
			t.Fatal(Err.Message)
		}
	}

	one, two := 1, 2
	poster := AppliedImage{TMDB_ID: "157239", LibraryTitle: "4K Series", ImageType: "poster", ServerID: "plex", ImageID: "a", ServerImageID: "upload://a", PictureHash: "a1", ServerUpdatedAt: 100, SavedAt: 10}
	titlecard := AppliedImage{TMDB_ID: "157239", LibraryTitle: "4K Series", ImageType: "titlecard", SeasonNumber: &one, EpisodeNumber: &two, ServerID: "plex", ImageID: "t", ServerImageID: "upload://t", SavedAt: 10, FromDownload: true}
	onSilo := poster
	onSilo.ServerID, onSilo.ServerImageID = "silo", "thumbhash"
	if Err := SaveAppliedImages(ctx, []AppliedImage{poster, titlecard, onSilo}); Err.Message != "" {
		t.Fatal(Err.Message)
	}

	// Each server keeps its own
	saved, Err := ListAppliedImages(ctx, "plex")
	if Err.Message != "" {
		t.Fatal(Err.Message)
	}
	if len(saved) != 2 || saved[0] != poster {
		t.Fatalf("saved = %+v, want the poster and the titlecard", saved)
	}
	card := saved[1]
	if card.SeasonNumber == nil || *card.SeasonNumber != 1 || card.EpisodeNumber == nil || *card.EpisodeNumber != 2 || !card.FromDownload {
		t.Errorf("titlecard = %+v, want season 1 episode 2 from a download", card)
	}

	// A download replaces the image that was already there, and it no longer counts as changed
	if _, err := db.conn.Exec(`UPDATE AppliedImages SET changed_at = 50, changed_to = 'upload://x' WHERE image_type = 'poster' AND server_id = 'plex'`); err != nil {
		t.Fatal(err)
	}
	if changed, _ := ListAppliedImages(ctx, "plex"); changed[0].ChangedAt != 50 || changed[0].ChangedTo != "upload://x" {
		t.Errorf("poster = %+v, want it changed", changed[0])
	}
	poster.ImageID, poster.ServerImageID, poster.PictureHash, poster.SavedAt, poster.FromDownload = "b", "upload://b", "b1", 60, true
	if Err := SaveAppliedImages(ctx, []AppliedImage{poster}); Err.Message != "" {
		t.Fatal(Err.Message)
	}
	if saved, _ = ListAppliedImages(ctx, "plex"); len(saved) != 2 || saved[0] != poster {
		t.Errorf("poster = %+v, want the downloaded one, not changed", saved[0])
	}

	// Forgetting an image leaves the item's others
	if Err := DeleteAppliedImages(ctx, []AppliedImage{titlecard}); Err.Message != "" {
		t.Fatal(Err.Message)
	}
	if saved, _ = ListAppliedImages(ctx, "plex"); len(saved) != 1 || saved[0] != poster {
		t.Errorf("saved = %+v, want only the poster", saved)
	}

	// Removing a server leaves the others
	if Err := DeleteAppliedImagesOfServer(ctx, "plex"); Err.Message != "" {
		t.Fatal(Err.Message)
	}
	plex, _ := ListAppliedImages(ctx, "plex")
	silo, _ := ListAppliedImages(ctx, "silo")
	if len(plex) != 0 || len(silo) != 1 {
		t.Errorf("plex = %d, silo = %d, want 0 and 1", len(plex), len(silo))
	}
}

func TestAppliedImagesFollowTheItem(t *testing.T) {
	db := openTestMediaDB(t)
	previousClient := Client
	Client = db
	t.Cleanup(func() { Client = previousClient })
	ctx := testContext()

	seedMediaItem(t, db.conn, "2", "4K Movies", "Directors Cut", "200", "movie")
	seedMediaItem(t, db.conn, "2", "4K Movies", "", "201", "movie")
	image := func(edition, imageType, serverImageID string) AppliedImage {
		return AppliedImage{TMDB_ID: "2", LibraryTitle: "4K Movies", Edition: edition, ImageType: imageType, ServerID: "plex", ImageID: "a", ServerImageID: serverImageID, SavedAt: 1}
	}
	if Err := SaveAppliedImages(ctx, []AppliedImage{
		image("Directors Cut", "poster", "cut poster"), image("Directors Cut", "backdrop", "cut backdrop"), image("", "poster", "own poster"),
	}); Err.Message != "" {
		t.Fatal(Err.Message)
	}

	// The new item's own poster wins, and the backdrop moves to it
	newItem := models.MediaItem{LibraryTitle: "4K Movies", RatingKey: "201", Type: "movie", Title: "Title", Year: 2024}
	if Err := db.MoveMediaItem(ctx, "2", "4K Movies", "Directors Cut", newItem, true); Err.Message != "" {
		t.Fatal(Err.Message)
	}
	saved, _ := ListAppliedImages(ctx, "plex")
	if len(saved) != 2 || saved[0].ServerImageID != "cut backdrop" || saved[1].ServerImageID != "own poster" || saved[0].Edition != "" {
		t.Errorf("saved = %+v, want the moved backdrop and the item's own poster", saved)
	}

	// Removing the item removes them
	if Err := DeleteMediaItemAndIgnoredStatus(ctx, "2", "4K Movies", ""); Err.Message != "" {
		t.Fatal(Err.Message)
	}
	if n := count(t, db.conn, `SELECT COUNT(*) FROM AppliedImages;`); n != 0 {
		t.Errorf("applied images left = %d, want 0", n)
	}
}
