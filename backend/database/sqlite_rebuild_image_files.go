package database

import (
	"aura/logging"
	"context"
	"database/sql"
	"regexp"
	"strings"
)

// The image types ImageFiles takes, the same as its CREATE TABLE
const imageFileTypes = "CHECK (image_type IN ('poster','backdrop','logo','square_art','thumb','season_poster','season_backdrop','titlecard'))"

// Any image type CHECK, as older versions had fewer types
var imageFileTypesCheck = regexp.MustCompile(`CHECK \(image_type IN \([^)]*\)\)`)

// The table's name, in quotes after a table was renamed to it, like a beta's rebuild did
var imageFilesTableName = regexp.MustCompile("^CREATE TABLE\\s+[\"`\\[]?ImageFiles[\"`\\]]?")

// RebuildImageFilesTable remakes ImageFiles so it takes every image type, keeping its rows and indexes
func RebuildImageFilesTable(ctx context.Context, conn *sql.DB) logging.LogErrorInfo {
	fail := func(message string, err error) logging.LogErrorInfo {
		return logging.LogErrorInfo{Message: message, Detail: map[string]any{"error": err.Error()}}
	}
	var table string
	if err := conn.QueryRowContext(ctx, `SELECT sql FROM sqlite_master WHERE type = 'table' AND name = 'ImageFiles';`).Scan(&table); err != nil {
		return fail("Failed to read the ImageFiles table", err)
	}
	// Already takes them, like a new install
	if strings.Contains(table, imageFileTypes) {
		return logging.LogErrorInfo{}
	}
	table = imageFileTypesCheck.ReplaceAllLiteralString(table, imageFileTypes)
	table = imageFilesTableName.ReplaceAllLiteralString(table, "CREATE TABLE ImageFiles_new")
	if !strings.HasPrefix(table, "CREATE TABLE ImageFiles_new") {
		return logging.LogErrorInfo{Message: "Failed to read the ImageFiles table", Detail: map[string]any{"table": table}}
	}

	rows, err := conn.QueryContext(ctx, `SELECT sql FROM sqlite_master WHERE type = 'index' AND tbl_name = 'ImageFiles' AND sql IS NOT NULL;`)
	if err != nil {
		return fail("Failed to read the ImageFiles indexes", err)
	}
	indexes := []string{}
	for rows.Next() {
		var index string
		if err := rows.Scan(&index); err != nil {
			rows.Close()
			return fail("Failed to read the ImageFiles indexes", err)
		}
		indexes = append(indexes, index)
	}
	rows.Close()

	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return fail("Failed to update the ImageFiles table", err)
	}
	defer func() { _ = tx.Rollback() }()
	queries := append([]string{
		"DROP TABLE IF EXISTS ImageFiles_new;",
		table,
		"INSERT INTO ImageFiles_new SELECT * FROM ImageFiles;",
		"DROP TABLE ImageFiles;",
		"ALTER TABLE ImageFiles_new RENAME TO ImageFiles;",
	}, indexes...)
	for _, query := range queries {
		if _, err := tx.ExecContext(ctx, query); err != nil {
			return logging.LogErrorInfo{Message: "Failed to update the ImageFiles table", Detail: map[string]any{"error": err.Error(), "query": query}}
		}
	}
	if err := tx.Commit(); err != nil {
		return fail("Failed to update the ImageFiles table", err)
	}
	return logging.LogErrorInfo{}
}
