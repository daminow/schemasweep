package model

import (
	"testing"

	"github.com/daminow/schemasweep/internal/dialect"
)

func TestTableNamesSorted(t *testing.T) {
	s := New(dialect.Postgres)
	for _, n := range []string{"zeta", "alpha", "mid"} {
		q := QualifiedName{Schema: "public", Name: n}
		s.Tables[q.String()] = &Table{Name: q}
	}
	got := s.TableNames()
	want := []string{"public.alpha", "public.mid", "public.zeta"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("TableNames() = %v, want %v", got, want)
		}
	}
	if s.Table(QualifiedName{Schema: "public", Name: "mid"}) == nil {
		t.Fatal("Table lookup failed")
	}
}

func TestColumnLookup(t *testing.T) {
	tb := &Table{Columns: []*Column{{Name: "id"}, {Name: "email"}}}
	if tb.Column("email") == nil || tb.Column("missing") != nil {
		t.Fatal("Column lookup wrong")
	}
}
