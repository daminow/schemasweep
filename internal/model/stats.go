package model

import "time"

// Stats holds runtime statistics read from a live database. Every field is
// optional: engines expose different counters and users may lack the
// privileges to read them. Rules must check Available and treat missing
// counters as "unknown", never as zero.
type Stats struct {
	Available bool `json:"available"`
	// Since is when the counters were last reset. Usage-based rules must
	// downgrade confidence when this window is short.
	Since   time.Time              `json:"since,omitzero"`
	Tables  map[string]TableStats  `json:"tables,omitempty"`
	Indexes map[string]IndexStats  `json:"indexes,omitempty"`
	Columns map[string]ColumnStats `json:"columns,omitempty"`
}

// TableStats is keyed by QualifiedName.String().
type TableStats struct {
	RowEstimate *int64 `json:"row_estimate,omitempty"`
	SizeBytes   *int64 `json:"size_bytes,omitempty"`
	SeqScans    *int64 `json:"seq_scans,omitempty"`
	IndexScans  *int64 `json:"index_scans,omitempty"`
	Inserts     *int64 `json:"inserts,omitempty"`
	Updates     *int64 `json:"updates,omitempty"`
	Deletes     *int64 `json:"deletes,omitempty"`
}

// IndexStats is keyed by "<schema>.<table>.<index>".
type IndexStats struct {
	Scans     *int64 `json:"scans,omitempty"`
	SizeBytes *int64 `json:"size_bytes,omitempty"`
}

// ColumnStats is keyed by "<schema>.<table>.<column>".
type ColumnStats struct {
	NullFraction  *float64 `json:"null_fraction,omitempty"`
	DistinctCount *float64 `json:"distinct_count,omitempty"`
}
