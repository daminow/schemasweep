package migrate

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/daminow/schemasweep/internal/dialect"
)

func write(t *testing.T, dir, name, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestGolangMigrateLoad(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "db", "migrations")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, dir, "10_later.up.sql", "SELECT 10;")
	write(t, dir, "2_second.up.sql", "SELECT 2; SELECT 22;")
	write(t, dir, "2_second.down.sql", "SELECT -2;")
	write(t, dir, "20240101120000_ts.up.sql", "SELECT 3;")
	write(t, dir, "README.md", "not a migration")

	src, err := DetectFormat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if src.Format() != "golang-migrate" {
		t.Fatalf("detected %q", src.Format())
	}
	migs, err := Load(context.Background(), src, root, dir, dialect.Postgres)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"2_second", "10_later", "20240101120000_ts"}
	if len(migs) != len(want) {
		t.Fatalf("got %d migrations", len(migs))
	}
	for i, w := range want {
		if migs[i].ID() != w {
			t.Errorf("migs[%d] = %q, want %q", i, migs[i].ID(), w)
		}
	}
	second := migs[0]
	if second.Up == nil || len(second.Up.Statements) != 2 || second.Down == nil {
		t.Fatalf("scripts not attached to the right migration: %+v", second)
	}
	if second.Up.Path != "db/migrations/2_second.up.sql" {
		t.Errorf("path = %q, want slash-separated relative path", second.Up.Path)
	}
	if migs[1].Down != nil {
		t.Error("10_later has no down script")
	}
}

func TestDetectFormatFails(t *testing.T) {
	if _, err := DetectFormat(t.TempDir()); err == nil {
		t.Fatal("empty dir must not match any format")
	}
}

func TestCompareVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"2", "10", -1},
		{"0002", "10", -1},
		{"20240101120000", "9", 1},
		{"99999999999999999999", "100000000000000000000", -1},
		{"007", "7", 0},
		{"v2", "v10", 1},
	}
	for _, c := range cases {
		if got := compareVersions(c.a, c.b); got != c.want {
			t.Errorf("compareVersions(%q, %q) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
}
