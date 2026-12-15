package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/daminow/schemasweep/internal/dialect"
)

func TestParseFull(t *testing.T) {
	doc := `
version: 1
dialect: postgresql
migrations:
  - path: db/migrations
    format: golang-migrate
  - path: prisma/migrations
database:
  dsn_env: APP_DB
  schemas: [public, billing]
code:
  paths: [backend, frontend/src]
  exclude: ["**/*.gen.go"]
rules:
  disable: [SCH009]
  severity: {MIG006: low}
report:
  formats: [json, sarif]
  fail_on: medium
`
	c, err := Parse([]byte(doc), "/proj")
	if err != nil {
		t.Fatal(err)
	}
	if c.Dialect != dialect.Postgres {
		t.Errorf("dialect = %q", c.Dialect)
	}
	if c.Migrations[1].Format != "auto" {
		t.Errorf("missing format must default to auto, got %q", c.Migrations[1].Format)
	}
	if c.Database.DSNEnv != "APP_DB" || c.Database.StatementTimeout != "30s" {
		t.Errorf("database = %+v", c.Database)
	}
	if c.Report.OutDir != ".schemasweep" || c.Report.FailOn != "medium" {
		t.Errorf("report = %+v", c.Report)
	}
}

func TestParseRejects(t *testing.T) {
	cases := map[string]string{
		"unknown field":   "version: 1\ndsn: postgres://x\n",
		"bad version":     "version: 7\n",
		"bad dialect":     "dialect: oracle\n",
		"bad format":      "migrations: [{path: m, format: liquibase}]\n",
		"missing path":    "migrations: [{format: goose}]\n",
		"bad fail_on":     "report: {fail_on: sometimes}\n",
		"bad severity":    "rules: {severity: {MIG001: huge}}\n",
		"bad report kind": "report: {formats: [html]}\n",
	}
	for name, doc := range cases {
		if _, err := Parse([]byte(doc), "/"); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
}

func TestDiscoverWithoutFile(t *testing.T) {
	dir := t.TempDir()
	c, err := Discover(dir)
	if err != nil {
		t.Fatal(err)
	}
	if c.Root != dir || len(c.Report.Formats) == 0 {
		t.Fatalf("defaults not applied: %+v", c)
	}
}

func TestDiscoverWithFile(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, FileName), []byte("dialect: sqlite\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := Discover(dir)
	if err != nil {
		t.Fatal(err)
	}
	if c.Dialect != dialect.SQLite {
		t.Fatalf("dialect = %q", c.Dialect)
	}
	if !strings.HasPrefix(c.Abs("db"), c.Root) {
		t.Fatalf("Abs must resolve against root: %q", c.Abs("db"))
	}
}
