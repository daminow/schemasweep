package sqlscan

import (
	"strings"
	"testing"

	"github.com/daminow/schemasweep/internal/dialect"
)

// FuzzSplit checks the invariants every caller relies on: no panic, and
// statements are in-bounds, ordered, non-overlapping slices of the input
// whose tokens lie inside the statement.
func FuzzSplit(f *testing.F) {
	seeds := []string{
		"SELECT 1;", "CREATE TABLE a (id int);", "$$ $tag$ x $tag$", "'unterminated",
		"/* /* */", "DELIMITER //\nSELECT 1//", "CREATE TRIGGER t BEGIN END;", "E'\\'",
		"`a`; [b]; \"c\"", "-- x\n#y\n", "\xef\xbb\xbfSELECT", "0x1F 1e+5 .5",
	}
	for _, s := range seeds {
		f.Add(s, uint8(0))
	}
	f.Fuzz(func(t *testing.T, src string, which uint8) {
		d := dialect.All[int(which)%len(dialect.All)]
		stmts, _ := Split(src, d)
		prevEnd := 0
		for i := range stmts {
			s := &stmts[i]
			if s.Start.Offset < prevEnd || s.End.Offset > len(src) || s.Start.Offset > s.End.Offset {
				t.Fatalf("statement %d out of order or bounds: %+v..%+v", i, s.Start, s.End)
			}
			if src[s.Start.Offset:s.End.Offset] != s.Text {
				t.Fatalf("statement %d text does not match its span", i)
			}
			for _, tok := range s.Tokens {
				if tok.Start < s.Start.Offset || tok.End > s.End.Offset || tok.Start >= tok.End {
					t.Fatalf("token outside statement %d", i)
				}
			}
			// Non-ASCII bytes lex as identifier characters (as in Postgres),
			// so only a truly empty text is a violation.
			if s.Text == "" || len(s.Tokens) == 0 {
				t.Fatalf("empty statement %d", i)
			}
			prevEnd = s.End.Offset
		}
	})
}

func BenchmarkSplit(b *testing.B) {
	unit := "CREATE TABLE t (id bigint PRIMARY KEY, name text NOT NULL DEFAULT 'x;y');\n" +
		"CREATE INDEX t_name ON t (name);\n-- comment\n" +
		"CREATE FUNCTION f() RETURNS int AS $$ SELECT 1; $$ LANGUAGE sql;\n"
	src := strings.Repeat(unit, 10000)
	b.SetBytes(int64(len(src)))
	b.ResetTimer()
	for b.Loop() {
		Split(src, dialect.Postgres)
	}
}
