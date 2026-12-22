package home

import (
	"aura/database"
	"aura/models"
	"fmt"
	"testing"
	"time"
)

func TestGroupActivity(t *testing.T) {
	now := time.Date(2026, 12, 8, 21, 0, 0, 0, time.UTC)
	event := func(ago time.Duration, title, setID, source string, images int) models.DownloadEvent {
		return models.DownloadEvent{MediaItemTitle: title, MediaItemType: "collection", LibraryTitle: "Movies", TMDB_ID: title,
			SetID: setID, Source: source, Kind: "download", ImagesSucceeded: images, CreatedAt: now.Add(-ago)}
	}
	events := []models.DownloadEvent{
		// The Download Window's poster and backdrop of one set, one second apart
		event(0, "Twilight Collection", "1", models.SourceDownloadWindow, 1),
		event(time.Second, "Twilight Collection", "1", models.SourceDownloadWindow, 1),
		event(time.Minute, "Naruto Collection", "2", models.SourceDownloadWindow, 1),
	}
	// A burst from Collections to Create
	for i := range 30 {
		events = append(events, event(10*time.Minute+time.Duration(i)*time.Second, fmt.Sprintf("Collection %d", i), "s", models.SourceFavoriteCreatorsNewCollection, 2))
	}
	// Two Auto Download updates aren't a burst
	events = append(events, event(time.Hour, "Dune Collection", "3", models.SourceAutoDownload, 1), event(time.Hour+time.Minute, "Alien Collection", "4", models.SourceAutoDownload, 1))

	rows := groupActivity(events, 12)
	if len(rows) != 5 {
		t.Fatalf("%d rows, want Twilight, Naruto, the burst, Dune and Alien", len(rows))
	}
	if rows[0].Title != "Twilight Collection" || rows[0].Images != 2 || rows[0].Group != nil {
		t.Errorf("Twilight = %+v, want one row with both images", rows[0].Activity)
	}
	if rows[1].Title != "Naruto Collection" || rows[1].Group != nil {
		t.Errorf("Naruto = %+v", rows[1].Activity)
	}
	group := rows[2]
	if group.Group == nil || group.Group.Count != 30 || group.Group.Items != 30 || len(group.Group.Entries) != 30 || group.Images != 60 ||
		group.Source != models.SourceFavoriteCreatorsNewCollection || group.Type != "collection" || group.LibraryTitle != "Movies" {
		t.Errorf("burst = %+v, group %+v", group.Activity, group.Group)
	}
	if rows[3].Group != nil || rows[4].Group != nil {
		t.Error("two downloads from one source aren't a burst")
	}

	// Three from the Download Window are a burst too
	window := append(events[:3:3], event(2*time.Minute, "Dune Collection", "5", models.SourceDownloadWindow, 1))
	if rows := groupActivity(window, 12); len(rows) != 1 || rows[0].Group == nil || rows[0].Group.Count != 3 || rows[0].Images != 4 {
		t.Errorf("Download Window rows = %d, want one burst of 3", len(rows))
	}

	// Several downloads of one item count it once
	same := []models.DownloadEvent{
		event(0, "Dune Collection", "1", models.SourceDownloadWindow, 1),
		event(time.Minute, "Dune Collection", "2", models.SourceDownloadWindow, 1),
		event(2*time.Minute, "Dune Collection", "3", models.SourceDownloadWindow, 1),
		event(3*time.Minute, "Alien Collection", "4", models.SourceDownloadWindow, 1),
	}
	if rows := groupActivity(same, 12); len(rows) != 1 || rows[0].Group == nil || rows[0].Group.Count != 4 || rows[0].Group.Items != 2 {
		t.Errorf("rows = %+v, want one burst of 4 downloads for 2 collections", rows)
	}

	// The limit counts a burst as one row
	if rows := groupActivity(events, 3); len(rows) != 3 || rows[2].Group == nil {
		t.Errorf("limited rows = %d", len(rows))
	}
}

func TestSavedPoster(t *testing.T) {
	saved := []database.SavedCollection{
		{LibraryTitle: "Movies", CollectionTMDB_ID: "726871", CollectionTitle: "Dune Collection", ImageType: "collection_poster", ImageID: "movies"},
		{LibraryTitle: "4K Movies", CollectionTMDB_ID: "726871", CollectionTitle: "Dune Collection", ImageType: "collection_backdrop", ImageID: "backdrop"},
		{LibraryTitle: "4K Movies", CollectionTMDB_ID: "726871", CollectionTitle: "Dune Collection", ImageType: "collection_poster", ImageID: "poster"},
	}
	tests := []struct {
		name, library, tmdbID, title string
		want                         string
	}{
		{"by TMDB ID", "4K Movies", "726871", "Dune", "poster"},
		{"by title", "4K Movies", "", "dune collection", "poster"},
		{"another collection", "4K Movies", "8091", "Alien Collection", ""},
		{"another library", "Series", "726871", "Dune Collection", ""},
	}
	for _, tt := range tests {
		entry := &activityEntry{Activity: Activity{LibraryTitle: tt.library, Title: tt.title}, tmdbID: tt.tmdbID}
		got := ""
		if poster := savedPoster(saved, entry); poster != nil {
			got = poster.ID
		}
		if got != tt.want {
			t.Errorf("%s: got %q, want %q", tt.name, got, tt.want)
		}
	}
}
