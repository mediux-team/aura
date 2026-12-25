package migration

import (
	"aura/config"
	"aura/database"
	"aura/logging"
	"aura/models"
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"
)

// openV7Database opens a database as aura v0.9.108 left it
func openV7Database(t *testing.T) (ctx context.Context, conn *sql.DB) {
	t.Helper()
	schema, err := os.ReadFile("testdata/v7.sql")
	if err != nil {
		t.Fatal(err)
	}

	t.Setenv(config.DatabasePathEnv, "")
	previousPath, previousClient := config.ConfigPath, database.Client
	config.ConfigPath = t.TempDir()
	old, err := sql.Open("sqlite", filepath.Join(config.ConfigPath, "AURA.db"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := old.Exec(string(schema)); err != nil {
		t.Fatal(err)
	}
	if err := old.Close(); err != nil {
		t.Fatal(err)
	}

	ctx, _ = logging.CreateLoggingContext(context.Background(), "test")
	t.Cleanup(func() {
		_ = database.Close(ctx)
		config.ConfigPath, database.Client = previousPath, previousClient
	})
	if _, Err := database.Init(ctx); Err.Message != "" {
		t.Fatal(Err.Message)
	}
	conn, _, Err := database.GetDBConnection(ctx)
	if Err.Message != "" {
		t.Fatal(Err.Message)
	}
	return ctx, conn
}

func count(t *testing.T, conn *sql.DB, query string) (n int) {
	t.Helper()
	if err := conn.QueryRow(query).Scan(&n); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return n
}

func checkUpgraded(t *testing.T, ctx context.Context, conn *sql.DB) {
	t.Helper()
	if version, Err := database.GetCurrentVersion(ctx); Err.Message != "" || version != database.LATEST_DB_VERSION {
		t.Errorf("version = %d, %s, want %d", version, Err.Message, database.LATEST_DB_VERSION)
	}
	saved, Err := database.GetAllSavedSets(ctx, models.DBFilter{ItemsPerPage: -1})
	if Err.Message != "" || len(saved.Items) != 2 {
		t.Errorf("saved sets = %d, %s, want 2", len(saved.Items), Err.Message)
	}
	for query, want := range map[string]int{
		`SELECT COUNT(*) FROM PosterSets WHERE creator IN ('creator', 'other')`:                                         2,
		`SELECT COUNT(*) FROM DownloadEvents WHERE source = 'backfill' AND estimated = 1`:                               2,
		`SELECT COUNT(*) FROM DownloadEvents WHERE set_id = '100' AND set_creator = 'creator' AND images_succeeded = 1`: 1,
		`SELECT COUNT(*) FROM DownloadEvents WHERE set_id = '200' AND set_creator = 'other' AND images_succeeded = 2`:   1,
		`SELECT COUNT(*) FROM PosterSets WHERE removed = 0`:                                                             2,
		`SELECT COUNT(*) FROM pragma_table_info('SavedCollections') WHERE name = 'removed'`:                             1,
		`SELECT COUNT(*) FROM AppliedImages`:                                                                            0,
		`SELECT COUNT(*) FROM pragma_foreign_key_check`:                                                                 0,
	} {
		if n := count(t, conn, query); n != want {
			t.Errorf("%s = %d, want %d", query, n, want)
		}
	}
}

func TestRunMigrationsFromV7(t *testing.T) {
	ctx, conn := openV7Database(t)
	if n, Err := RunMigrations(); Err.Message != "" || n != database.LATEST_DB_VERSION-7 {
		t.Fatalf("RunMigrations = %d, %s", n, Err.Message)
	}
	checkUpgraded(t, ctx, conn)
}

// aura v1.0.0 to v1.1.5 stopped at version 14, after creating the statistics tables
func TestRunMigrationsStuckAtV14(t *testing.T) {
	ctx, conn := openV7Database(t)
	for v, migrate := range []func(context.Context) logging.LogErrorInfo{
		migrate_7_to_8, migrate_8_to_9, migrate_9_to_10, migrate_10_to_11, migrate_11_to_12, migrate_12_to_13, migrate_13_to_14,
	} {
		if Err := migrate(ctx); Err.Message != "" {
			t.Fatalf("migration from v%d: %s", v+7, Err.Message)
		}
	}
	if Err := database.UpdateVersionTable(ctx, 14); Err.Message != "" {
		t.Fatal(Err.Message)
	}
	if Err := database.CreateStatisticsTables(ctx); Err.Message != "" {
		t.Fatal(Err.Message)
	}

	if _, Err := RunMigrations(); Err.Message != "" {
		t.Fatal(Err.Message)
	}
	checkUpgraded(t, ctx, conn)
}
