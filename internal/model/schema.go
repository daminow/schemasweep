// Package model is the dialect-neutral schema representation. Both the
// migration replayer and the live database inspectors produce a *Schema, so
// rules can run identically on "what migrations say" and "what the database
// has", and drift is a plain diff of two values.
package model

import (
	"sort"

	"github.com/daminow/schemasweep/internal/dialect"
)

// QualifiedName names a schema-level object. Both parts are already folded
// with dialect.FoldIdent.
type QualifiedName struct {
	Schema string `json:"schema,omitempty"`
	Name   string `json:"name"`
}

func (q QualifiedName) String() string {
	if q.Schema == "" {
		return q.Name
	}
	return q.Schema + "." + q.Name
}

// Origin records where an object came from: a migration statement, or the
// live catalog when Migration is empty.
type Origin struct {
	Migration string `json:"migration,omitempty"`
	File      string `json:"file,omitempty"`
	Line      int    `json:"line,omitempty"`
}

// Schema is a whole database namespace set.
type Schema struct {
	Dialect   dialect.Dialect      `json:"dialect"`
	Tables    map[string]*Table    `json:"tables"`
	Views     map[string]*View     `json:"views,omitempty"`
	Sequences map[string]*Sequence `json:"sequences,omitempty"`
	Enums     map[string]*Enum     `json:"enums,omitempty"`
	Routines  map[string]*Routine  `json:"routines,omitempty"`
	Triggers  map[string]*Trigger  `json:"triggers,omitempty"`
}

// New returns an empty schema for d.
func New(d dialect.Dialect) *Schema {
	return &Schema{
		Dialect:   d,
		Tables:    map[string]*Table{},
		Views:     map[string]*View{},
		Sequences: map[string]*Sequence{},
		Enums:     map[string]*Enum{},
		Routines:  map[string]*Routine{},
		Triggers:  map[string]*Trigger{},
	}
}

// TableNames returns table keys in sorted order; iterate through it instead of
// ranging over the map so output stays deterministic.
func (s *Schema) TableNames() []string { return sortedKeys(s.Tables) }

// Table looks a table up by qualified name.
func (s *Schema) Table(q QualifiedName) *Table { return s.Tables[q.String()] }

// Table is a base table.
type Table struct {
	Name        QualifiedName `json:"name"`
	Columns     []*Column     `json:"columns"`
	PrimaryKey  *Constraint   `json:"primary_key,omitempty"`
	Uniques     []*Constraint `json:"uniques,omitempty"`
	Checks      []*Constraint `json:"checks,omitempty"`
	Indexes     []*Index      `json:"indexes,omitempty"`
	ForeignKeys []*ForeignKey `json:"foreign_keys,omitempty"`
	Comment     string        `json:"comment,omitempty"`
	Origin      Origin        `json:"origin"`
}

// Column returns the column with the folded name, or nil.
func (t *Table) Column(name string) *Column {
	for _, c := range t.Columns {
		if c.Name == name {
			return c
		}
	}
	return nil
}

// Column is a table column. Type is normalized by the producer (for example
// "int4" and "integer" both become "integer") so comparisons are textual.
type Column struct {
	Name      string  `json:"name"`
	Type      string  `json:"type"`
	Nullable  bool    `json:"nullable"`
	Default   *string `json:"default,omitempty"`
	Identity  bool    `json:"identity,omitempty"`
	Generated string  `json:"generated,omitempty"`
	Comment   string  `json:"comment,omitempty"`
	Origin    Origin  `json:"origin"`
}

// IndexKey is one indexed element: a column or an expression.
type IndexKey struct {
	Column     string `json:"column,omitempty"`
	Expression string `json:"expression,omitempty"`
	Descending bool   `json:"descending,omitempty"`
	Collation  string `json:"collation,omitempty"`
	OpClass    string `json:"opclass,omitempty"`
}

// Index is a secondary index, including the ones backing constraints.
type Index struct {
	Name      string     `json:"name"`
	Keys      []IndexKey `json:"keys"`
	Include   []string   `json:"include,omitempty"`
	Unique    bool       `json:"unique,omitempty"`
	Primary   bool       `json:"primary,omitempty"`
	Method    string     `json:"method,omitempty"`
	Predicate string     `json:"predicate,omitempty"`
	// Constraint is set when the index backs a PRIMARY KEY or UNIQUE
	// constraint; such indexes cannot simply be dropped.
	Constraint string `json:"constraint,omitempty"`
	Origin     Origin `json:"origin"`
}

// ConstraintKind distinguishes table constraints.
type ConstraintKind string

const (
	ConstraintPrimaryKey ConstraintKind = "primary_key"
	ConstraintUnique     ConstraintKind = "unique"
	ConstraintCheck      ConstraintKind = "check"
	ConstraintExclude    ConstraintKind = "exclude"
)

// Constraint is a non-FK table constraint.
type Constraint struct {
	Name       string         `json:"name,omitempty"`
	Kind       ConstraintKind `json:"kind"`
	Columns    []string       `json:"columns,omitempty"`
	Expression string         `json:"expression,omitempty"`
	Origin     Origin         `json:"origin"`
}

// ForeignKey is a referential constraint.
type ForeignKey struct {
	Name       string        `json:"name,omitempty"`
	Columns    []string      `json:"columns"`
	RefTable   QualifiedName `json:"ref_table"`
	RefColumns []string      `json:"ref_columns"`
	OnDelete   string        `json:"on_delete,omitempty"`
	OnUpdate   string        `json:"on_update,omitempty"`
	Origin     Origin        `json:"origin"`
}

// View is a view or materialized view. Definition is kept verbatim so that
// usage analysis can search it for column references.
type View struct {
	Name         QualifiedName `json:"name"`
	Materialized bool          `json:"materialized,omitempty"`
	Definition   string        `json:"definition"`
	Origin       Origin        `json:"origin"`
}

// Sequence is a standalone or owned sequence.
type Sequence struct {
	Name    QualifiedName `json:"name"`
	OwnedBy string        `json:"owned_by,omitempty"`
	Origin  Origin        `json:"origin"`
}

// Enum is a user-defined enum type (Postgres) or an inline ENUM column type
// lifted to a name (MySQL: "<table>.<column>").
type Enum struct {
	Name   QualifiedName `json:"name"`
	Values []string      `json:"values"`
	Origin Origin        `json:"origin"`
}

// Routine is a function or procedure; Body is searched for references.
type Routine struct {
	Name   QualifiedName `json:"name"`
	Kind   string        `json:"kind"`
	Body   string        `json:"body"`
	Origin Origin        `json:"origin"`
}

// Trigger is a table trigger.
type Trigger struct {
	Name   QualifiedName `json:"name"`
	Table  QualifiedName `json:"table"`
	Body   string        `json:"body"`
	Origin Origin        `json:"origin"`
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
