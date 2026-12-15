package sqlscan

import (
	"strings"
	"testing"

	"github.com/daminow/schemasweep/internal/dialect"
)

func texts(stmts []Statement) []string {
	out := make([]string, len(stmts))
	for i := range stmts {
		out[i] = stmts[i].Text
	}
	return out
}

func TestSplit(t *testing.T) {
	cases := []struct {
		name  string
		d     dialect.Dialect
		src   string
		want  []string
		diags int
	}{
		{
			name: "basic with comments and empty statements",
			d:    dialect.Postgres,
			src:  "-- header; not a split\nCREATE TABLE a (id int);;\n/* x; y */ DROP TABLE b;",
			want: []string{"CREATE TABLE a (id int)", "DROP TABLE b"},
		},
		{
			name: "string and quoted identifier with semicolons",
			d:    dialect.Postgres,
			src:  `INSERT INTO "we;ird" VALUES ('a;b', 'it''s;');SELECT 1`,
			want: []string{`INSERT INTO "we;ird" VALUES ('a;b', 'it''s;')`, "SELECT 1"},
		},
		{
			name: "postgres dollar-quoted function body",
			d:    dialect.Postgres,
			src: "CREATE FUNCTION f() RETURNS trigger AS $body$\nBEGIN\n  NEW.x := 1;\n  RETURN NEW;\nEND;\n$body$ LANGUAGE plpgsql;\n" +
				"DO $$ BEGIN PERFORM 1; END $$;",
			want: []string{
				"CREATE FUNCTION f() RETURNS trigger AS $body$\nBEGIN\n  NEW.x := 1;\n  RETURN NEW;\nEND;\n$body$ LANGUAGE plpgsql",
				"DO $$ BEGIN PERFORM 1; END $$",
			},
		},
		{
			name: "postgres positional params are not dollar quotes",
			d:    dialect.Postgres,
			src:  "SELECT $1, $2::int; SELECT a$b FROM t",
			want: []string{"SELECT $1, $2::int", "SELECT a$b FROM t"},
		},
		{
			name: "postgres nested block comments",
			d:    dialect.Postgres,
			src:  "/* outer /* inner; */ still; */ SELECT 1; SELECT 2",
			want: []string{"SELECT 1", "SELECT 2"},
		},
		{
			name: "postgres escape string",
			d:    dialect.Postgres,
			src:  `SELECT E'a\';b'; SELECT 2`,
			want: []string{`SELECT E'a\';b'`, "SELECT 2"},
		},
		{
			name: "postgres BEGIN ATOMIC body",
			d:    dialect.Postgres,
			src:  "CREATE FUNCTION g() RETURNS int LANGUAGE sql BEGIN ATOMIC SELECT 1; SELECT CASE WHEN true THEN 2 END; END; SELECT 3",
			want: []string{"CREATE FUNCTION g() RETURNS int LANGUAGE sql BEGIN ATOMIC SELECT 1; SELECT CASE WHEN true THEN 2 END; END", "SELECT 3"},
		},
		{
			name: "transaction BEGIN is a plain statement",
			d:    dialect.Postgres,
			src:  "BEGIN; ALTER TABLE a ADD COLUMN b int; COMMIT;",
			want: []string{"BEGIN", "ALTER TABLE a ADD COLUMN b int", "COMMIT"},
		},
		{
			name: "mysql delimiter command",
			d:    dialect.MySQL,
			src:  "DELIMITER $$\nCREATE TRIGGER t BEFORE INSERT ON a FOR EACH ROW BEGIN SET NEW.x = 1; END$$\nDELIMITER ;\nSELECT 1;",
			want: []string{"CREATE TRIGGER t BEFORE INSERT ON a FOR EACH ROW BEGIN SET NEW.x = 1; END", "SELECT 1"},
		},
		{
			name: "mysql routine without delimiter",
			d:    dialect.MySQL,
			src:  "CREATE PROCEDURE p() BEGIN IF 1 THEN SELECT 1; END IF; WHILE 0 DO SELECT 2; END WHILE; END; SELECT 3;",
			want: []string{"CREATE PROCEDURE p() BEGIN IF 1 THEN SELECT 1; END IF; WHILE 0 DO SELECT 2; END WHILE; END", "SELECT 3"},
		},
		{
			name: "mysql comments, backticks and backslash strings",
			d:    dialect.MySQL,
			src:  "# hash; comment\nSELECT `a;b`, 'x\\';y', \"q;\" FROM t; -- tail;\nSELECT 5--3;",
			want: []string{"SELECT `a;b`, 'x\\';y', \"q;\" FROM t", "SELECT 5--3"},
		},
		{
			name: "mysql executable comments are kept",
			d:    dialect.MySQL,
			src:  "/*!40101 SET NAMES utf8 */;\nCREATE TABLE a (id int) /*!50100 PARTITION BY HASH(id) */;",
			want: []string{"/*!40101 SET NAMES utf8 */", "CREATE TABLE a (id int) /*!50100 PARTITION BY HASH(id) */"},
		},
		{
			name: "sqlite trigger body",
			d:    dialect.SQLite,
			src:  "CREATE TRIGGER tr AFTER UPDATE ON a BEGIN UPDATE b SET x = CASE WHEN 1 THEN 2 END; DELETE FROM c; END; SELECT [we;ird] FROM a;",
			want: []string{"CREATE TRIGGER tr AFTER UPDATE ON a BEGIN UPDATE b SET x = CASE WHEN 1 THEN 2 END; DELETE FROM c; END", "SELECT [we;ird] FROM a"},
		},
		{
			name: "create table with column named function is not a routine",
			d:    dialect.SQLite,
			src:  "CREATE TABLE t (function text, x int DEFAULT (CASE WHEN 1 THEN 1 END)); SELECT 1;",
			want: []string{"CREATE TABLE t (function text, x int DEFAULT (CASE WHEN 1 THEN 1 END))", "SELECT 1"},
		},
		{
			name:  "unterminated string is reported and kept",
			d:     dialect.Postgres,
			src:   "SELECT 1; SELECT 'oops",
			want:  []string{"SELECT 1", "SELECT 'oops"},
			diags: 1,
		},
		{
			name: "utf8 bom and crlf",
			d:    dialect.Postgres,
			src:  utf8BOM + "SELECT 1;\r\nSELECT 2;\r\n",
			want: []string{"SELECT 1", "SELECT 2"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			stmts, diags := Split(tc.src, tc.d)
			got := texts(stmts)
			if strings.Join(got, "\n---\n") != strings.Join(tc.want, "\n---\n") {
				t.Fatalf("statements mismatch\n got: %q\nwant: %q", got, tc.want)
			}
			if len(diags) != tc.diags {
				t.Fatalf("diagnostics = %v, want %d", diags, tc.diags)
			}
		})
	}
}

func TestSplitPositions(t *testing.T) {
	src := "SELECT 1;\n\n  CREATE TABLE a (\n  id int\n);"
	stmts, _ := Split(src, dialect.Postgres)
	if len(stmts) != 2 {
		t.Fatalf("got %d statements", len(stmts))
	}
	s := stmts[1]
	if s.Start.Line != 3 || s.Start.Col != 3 {
		t.Errorf("start = %+v, want line 3 col 3", s.Start)
	}
	if s.End.Line != 5 || s.End.Col != 2 {
		t.Errorf("end = %+v, want line 5 col 2", s.End)
	}
	if s.Index != 1 || !s.HasPrefix("CREATE", "TABLE") || s.Word(2) != "A" {
		t.Errorf("helpers wrong: index=%d word2=%q", s.Index, s.Word(2))
	}
}

func TestNormalize(t *testing.T) {
	a, _ := Split("create   table Foo ( id  int ) -- c", dialect.Postgres)
	b, _ := Split("CREATE TABLE foo(\n\tid INT\n)", dialect.Postgres)
	if Normalize(&a[0]) != Normalize(&b[0]) {
		t.Fatalf("%q != %q", Normalize(&a[0]), Normalize(&b[0]))
	}
	c, _ := Split(`CREATE TABLE "Foo" (id int)`, dialect.Postgres)
	if Normalize(&a[0]) == Normalize(&c[0]) {
		t.Fatal("quoted identifiers must keep their case")
	}
}
