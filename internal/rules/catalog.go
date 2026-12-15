package rules

import (
	"github.com/daminow/schemasweep/internal/dialect"
	"github.com/daminow/schemasweep/internal/finding"
)

// The full catalog. A nil check marks a rule specified in docs/RULES.md but
// not implemented yet; `schemasweep rules` shows both kinds.
func init() {
	const (
		mig = finding.CategoryMigrations
		saf = finding.CategorySafety
		sch = finding.CategorySchema
		prf = finding.CategoryPerformance
		use = finding.CategoryUsage
	)
	pg := []dialect.Dialect{dialect.Postgres}
	m := []Input{InputMigrations}
	s := []Input{InputSchema}

	define(Meta{ID: "MIG001", Title: "Duplicate migration version", Category: mig, Severity: finding.High, Requires: m}, checkDuplicateVersion)
	define(Meta{ID: "MIG002", Title: "Inconsistent migration versioning", Category: mig, Severity: finding.Info, Requires: m}, nil)
	define(Meta{ID: "MIG003", Title: "Object created and later dropped", Category: mig, Severity: finding.Low, Requires: m}, nil)
	define(Meta{ID: "MIG004", Title: "Column churn across migrations", Category: mig, Severity: finding.Low, Requires: m}, nil)
	define(Meta{ID: "MIG005", Title: "Duplicate statement in migrations", Category: mig, Severity: finding.Medium, Requires: m}, checkDuplicateStatement)
	define(Meta{ID: "MIG006", Title: "Missing down migration", Category: mig, Severity: finding.Low, Requires: m}, nil)
	define(Meta{ID: "MIG007", Title: "Down migration does not invert up", Category: mig, Severity: finding.High, Requires: m}, nil)
	define(Meta{ID: "MIG008", Title: "Data change inside schema migration", Category: mig, Severity: finding.Medium, Requires: m}, nil)
	define(Meta{ID: "MIG009", Title: "Statement not understood by the DDL parser", Category: mig, Severity: finding.Info, Requires: m}, nil)
	define(Meta{ID: "MIG010", Title: "History prefix can be squashed into a baseline", Category: mig, Severity: finding.Info, Requires: m}, nil)
	define(Meta{ID: "MIG011", Title: "Malformed SQL in migration", Category: mig, Severity: finding.High, Requires: m}, checkLexerDiagnostics)
	define(Meta{ID: "MIG012", Title: "Migration ordering conflict between branches", Category: mig, Severity: finding.Medium, Requires: m}, nil)
	define(Meta{ID: "MIG013", Title: "Empty migration", Category: mig, Severity: finding.Low, Requires: m}, checkEmptyMigration)

	define(Meta{ID: "SAF001", Title: "Index built without CONCURRENTLY on existing table", Category: saf, Severity: finding.Medium, Requires: m, Dialects: pg}, nil)
	define(Meta{ID: "SAF002", Title: "NOT NULL column added without default", Category: saf, Severity: finding.High, Requires: m}, nil)
	define(Meta{ID: "SAF003", Title: "Column type change rewrites the table", Category: saf, Severity: finding.Medium, Requires: m}, nil)
	define(Meta{ID: "SAF004", Title: "Dropped or renamed object still referenced by code", Category: saf, Severity: finding.Critical, Requires: []Input{InputMigrations, InputUsage}}, nil)
	define(Meta{ID: "SAF005", Title: "Foreign key added without NOT VALID", Category: saf, Severity: finding.Medium, Requires: m, Dialects: pg}, nil)
	define(Meta{ID: "SAF006", Title: "CONCURRENTLY inside a transaction", Category: saf, Severity: finding.High, Requires: m, Dialects: pg}, nil)
	define(Meta{ID: "SAF007", Title: "Destructive statement", Category: saf, Severity: finding.Info, Requires: m}, nil)

	define(Meta{ID: "SCH001", Title: "Duplicate index", Category: sch, Severity: finding.Medium, Requires: s}, nil)
	define(Meta{ID: "SCH002", Title: "Redundant prefix index", Category: sch, Severity: finding.Low, Requires: s}, nil)
	define(Meta{ID: "SCH003", Title: "Foreign key without supporting index", Category: sch, Severity: finding.Medium, Requires: s}, nil)
	define(Meta{ID: "SCH004", Title: "Table without primary key", Category: sch, Severity: finding.Medium, Requires: s}, nil)
	define(Meta{ID: "SCH005", Title: "Questionable column type", Category: sch, Severity: finding.Low, Requires: s}, nil)
	define(Meta{ID: "SCH006", Title: "Orphan sequence or unused type", Category: sch, Severity: finding.Low, Requires: s}, nil)
	define(Meta{ID: "SCH007", Title: "Duplicate constraint", Category: sch, Severity: finding.Low, Requires: s}, nil)
	define(Meta{ID: "SCH008", Title: "Inconsistent naming", Category: sch, Severity: finding.Info, Requires: s}, nil)
	define(Meta{ID: "SCH009", Title: "Schema drift between migrations and database", Category: sch, Severity: finding.High, Requires: []Input{InputSchema, InputLive}}, nil)

	st := []Input{InputLive, InputStats}
	define(Meta{ID: "PRF001", Title: "Unused index", Category: prf, Severity: finding.Medium, Requires: st}, nil)
	define(Meta{ID: "PRF002", Title: "Column is always NULL", Category: prf, Severity: finding.Low, Requires: st}, nil)
	define(Meta{ID: "PRF003", Title: "Column holds a single value", Category: prf, Severity: finding.Info, Requires: st}, nil)
	define(Meta{ID: "PRF004", Title: "Table is empty and never written", Category: prf, Severity: finding.Low, Requires: st}, nil)
	define(Meta{ID: "PRF005", Title: "Table or index bloat", Category: prf, Severity: finding.Low, Requires: st, Dialects: pg}, nil)
	define(Meta{ID: "PRF006", Title: "Large table read by sequential scans", Category: prf, Severity: finding.Medium, Requires: st}, nil)

	u := []Input{InputSchema, InputUsage}
	define(Meta{ID: "USE001", Title: "Column not referenced by code", Category: use, Severity: finding.Medium, Requires: u}, nil)
	define(Meta{ID: "USE002", Title: "Table not referenced by code", Category: use, Severity: finding.Medium, Requires: u}, nil)
	define(Meta{ID: "USE003", Title: "Code references a missing table or column", Category: use, Severity: finding.High, Requires: u}, nil)
}
