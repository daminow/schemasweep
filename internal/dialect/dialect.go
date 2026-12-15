// Package dialect describes the SQL engines schemasweep understands and the
// engine-specific rules for identifiers that every other package must share.
package dialect

import (
	"fmt"
	"strings"
)

// Dialect identifies a SQL engine family.
type Dialect string

const (
	Unknown  Dialect = ""
	Postgres Dialect = "postgres"
	MySQL    Dialect = "mysql"
	SQLite   Dialect = "sqlite"
)

// All lists the supported dialects in a stable order.
var All = []Dialect{Postgres, MySQL, SQLite}

// Parse accepts the canonical names and common aliases.
func Parse(s string) (Dialect, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "postgres", "postgresql", "pg", "pgx":
		return Postgres, nil
	case "mysql", "mariadb":
		return MySQL, nil
	case "sqlite", "sqlite3":
		return SQLite, nil
	case "", "auto":
		return Unknown, nil
	}
	return Unknown, fmt.Errorf("unknown dialect %q (want postgres, mysql or sqlite)", s)
}

func (d Dialect) String() string {
	if d == Unknown {
		return "auto"
	}
	return string(d)
}

// FoldIdent returns the key under which an identifier is stored in the schema
// model, so that `Users`, users and "users" compare the way the engine does.
//
// Postgres folds unquoted identifiers to lower case and keeps quoted ones
// verbatim. MySQL column names are case-insensitive everywhere and table
// names are case-insensitive on the platforms that matter for migrations
// (lower_case_table_names=1/2), so both are lower-cased. SQLite compares
// identifiers case-insensitively for ASCII.
func (d Dialect) FoldIdent(ident string, quoted bool) string {
	if d == Postgres && quoted {
		return ident
	}
	return strings.ToLower(ident)
}

// DefaultSchema is the namespace used for unqualified object names.
func (d Dialect) DefaultSchema() string {
	switch d {
	case Postgres:
		return "public"
	case SQLite:
		return "main"
	}
	return ""
}

// HashComments reports whether `#` starts a line comment.
func (d Dialect) HashComments() bool { return d == MySQL }

// NestedBlockComments reports whether /* */ comments nest.
func (d Dialect) NestedBlockComments() bool { return d == Postgres }

// BackslashEscapes reports whether backslash escapes inside ordinary string
// literals (MySQL default sql_mode).
func (d Dialect) BackslashEscapes() bool { return d == MySQL }

// DollarQuotes reports whether $tag$...$tag$ string literals exist.
func (d Dialect) DollarQuotes() bool { return d == Postgres || d == Unknown }

// DoubleQuoteIsString reports whether "..." is a string literal rather than
// a quoted identifier (MySQL without ANSI_QUOTES).
func (d Dialect) DoubleQuoteIsString() bool { return d == MySQL }
