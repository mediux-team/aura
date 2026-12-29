package database

import (
	"aura/searchtext"
	"database/sql/driver"
	"strings"

	"modernc.org/sqlite"
)

// search_text(value) is the text with plain characters, for comparing with likeContains
func init() {
	sqlite.MustRegisterDeterministicScalarFunction("search_text", 1, func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
		switch value := args[0].(type) {
		case string:
			return searchtext.Fold(value), nil
		case []byte:
			return searchtext.Fold(string(value)), nil
		}
		return args[0], nil
	})
}

// likeContains is a LIKE pattern matching search_text that contains search, used with ESCAPE '\'
func likeContains(search string) string {
	escaped := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(searchtext.Fold(strings.TrimSpace(search)))
	return "%" + escaped + "%"
}
