package rules

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/daminow/schemasweep/internal/config"
	"github.com/daminow/schemasweep/internal/dialect"
	"github.com/daminow/schemasweep/internal/finding"
	"github.com/daminow/schemasweep/internal/migrate"
	"github.com/daminow/schemasweep/internal/sqlscan"
)

func script(path, sql string) *migrate.Script {
	stmts, diags := sqlscan.Split(sql, dialect.Postgres)
	return &migrate.Script{Path: path, Statements: stmts, Diagnostics: diags}
}

func run(t *testing.T, migs []migrate.Migration, cfg *config.Config) []finding.Finding {
	t.Helper()
	fs, _ := Run(&Context{Config: cfg, Dialect: dialect.Postgres, Migrations: migs})
	return fs
}

func byRule(fs []finding.Finding, id string) []finding.Finding {
	var out []finding.Finding
	for _, f := range fs {
		if f.RuleID == id {
			out = append(out, f)
		}
	}
	return out
}

func TestDuplicateVersion(t *testing.T) {
	fs := run(t, []migrate.Migration{
		{Version: "0002", Name: "a", Up: script("m/0002_a.up.sql", "SELECT 1;")},
		{Version: "2", Name: "b", Up: script("m/2_b.up.sql", "SELECT 2;")},
		{Version: "3", Name: "c", Up: script("m/3_c.up.sql", "SELECT 3;")},
	}, nil)
	got := byRule(fs, "MIG001")
	if len(got) != 1 || len(got[0].Locations) != 2 {
		t.Fatalf("MIG001 = %+v", got)
	}
	if got[0].Severity != finding.High || got[0].Fingerprint == "" {
		t.Fatalf("engine must stamp severity and fingerprint: %+v", got[0])
	}
}

func TestDuplicateStatement(t *testing.T) {
	fs := run(t, []migrate.Migration{
		{Version: "1", Up: script("1.up.sql", "BEGIN; CREATE INDEX i ON t (a); COMMIT;")},
		{Version: "2", Up: script("2.up.sql", "BEGIN;\ncreate index i on t(a);\nCOMMIT;")},
	}, nil)
	got := byRule(fs, "MIG005")
	if len(got) != 1 {
		t.Fatalf("want exactly one duplicate (BEGIN/COMMIT ignored), got %+v", got)
	}
	if got[0].Confidence != finding.ConfidenceMedium || !got[0].NeedsJudgment() {
		t.Fatal("duplicate statements need a judgment call")
	}
	if got[0].Locations[1].Line != 2 {
		t.Fatalf("line = %d, want 2", got[0].Locations[1].Line)
	}
}

func TestEmptyAndMalformed(t *testing.T) {
	fs := run(t, []migrate.Migration{
		{Version: "1", Up: script("1.up.sql", "-- nothing here\n")},
		{Version: "2", Up: script("2.up.sql", "SELECT 'oops;")},
	}, nil)
	if len(byRule(fs, "MIG013")) != 1 {
		t.Errorf("MIG013 missing: %+v", fs)
	}
	if len(byRule(fs, "MIG011")) != 1 {
		t.Errorf("MIG011 missing: %+v", fs)
	}
}

func TestConfigDisableAndSeverity(t *testing.T) {
	cfg := config.Default(".")
	cfg.Rules.Disable = []string{"MIG013"}
	cfg.Rules.Severity = map[string]string{"MIG011": "critical"}
	fs, skipped := Run(&Context{Config: cfg, Dialect: dialect.Postgres, Migrations: []migrate.Migration{
		{Version: "1", Up: script("1.up.sql", "")},
		{Version: "2", Up: script("2.up.sql", "'x")},
	}})
	if len(byRule(fs, "MIG013")) != 0 {
		t.Error("disabled rule ran")
	}
	if m := byRule(fs, "MIG011"); len(m) != 1 || m[0].Severity != finding.Critical {
		t.Errorf("severity override not applied: %+v", m)
	}
	found := false
	for _, s := range skipped {
		found = found || s.RuleID == "MIG013"
	}
	if !found {
		t.Error("disabled rule must be listed as skipped")
	}
}

// TestCatalogDocumented keeps docs/RULES.md and the catalog in sync.
func TestCatalogDocumented(t *testing.T) {
	data, err := os.ReadFile("../../docs/RULES.md")
	if err != nil {
		t.Fatal(err)
	}
	doc := string(data)
	for _, m := range All() {
		if !strings.Contains(doc, "### "+m.ID+" ") {
			t.Errorf("%s is not documented in docs/RULES.md (expected a '### %s — ...' heading)", m.ID, m.ID)
		}
	}
	heading := regexp.MustCompile(`(?m)^### ([A-Z]{3}[0-9]{3}) `)
	for _, mm := range heading.FindAllStringSubmatch(doc, -1) {
		if _, ok := catalog[mm[1]]; !ok {
			t.Errorf("docs/RULES.md documents %s, which is not in the catalog", mm[1])
		}
	}
}
