package dialect

import "testing"

func TestParse(t *testing.T) {
	cases := map[string]Dialect{
		"postgres": Postgres, "PostgreSQL": Postgres, "pg": Postgres,
		"mysql": MySQL, "MariaDB": MySQL,
		"sqlite3": SQLite, "sqlite": SQLite,
		"": Unknown, "auto": Unknown,
	}
	for in, want := range cases {
		got, err := Parse(in)
		if err != nil || got != want {
			t.Errorf("Parse(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	if _, err := Parse("oracle"); err == nil {
		t.Error("Parse(oracle) should fail")
	}
}

func TestFoldIdent(t *testing.T) {
	if got := Postgres.FoldIdent("Users", false); got != "users" {
		t.Errorf("unquoted pg ident: %q", got)
	}
	if got := Postgres.FoldIdent("Users", true); got != "Users" {
		t.Errorf("quoted pg ident must keep case: %q", got)
	}
	if got := MySQL.FoldIdent("Users", true); got != "users" {
		t.Errorf("mysql ident: %q", got)
	}
}
