package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func run(args ...string) (int, string, string) {
	var out, errb bytes.Buffer
	code := Run(context.Background(), args, &out, &errb)
	return code, out.String(), errb.String()
}

func TestNoArgsIsUsageError(t *testing.T) {
	if code, _, stderr := run(); code != ExitUsage || !strings.Contains(stderr, "Usage") {
		t.Fatalf("code=%d stderr=%q", code, stderr)
	}
}

func TestUnknownCommand(t *testing.T) {
	if code, _, _ := run("frobnicate"); code != ExitUsage {
		t.Fatalf("code=%d", code)
	}
}

func TestRulesJSON(t *testing.T) {
	code, out, _ := run("rules", "--json")
	if code != ExitOK {
		t.Fatalf("code=%d", code)
	}
	var metas []map[string]any
	if err := json.Unmarshal([]byte(out), &metas); err != nil || len(metas) == 0 {
		t.Fatalf("bad json: %v", err)
	}
}

func TestSplit(t *testing.T) {
	p := filepath.Join(t.TempDir(), "a.sql")
	if err := os.WriteFile(p, []byte("SELECT 1; SELECT 'x;y';"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out, stderr := run("split", "--dialect", "mysql", p)
	if code != ExitOK {
		t.Fatalf("code=%d stderr=%s", code, stderr)
	}
	if !strings.Contains(out, `"SELECT 'x;y'"`) {
		t.Fatalf("unexpected output: %s", out)
	}
	if code, _, _ := run("split"); code != ExitUsage {
		t.Fatalf("missing FILE must be a usage error, got %d", code)
	}
}

func TestAnalyzeFixtureExitCodes(t *testing.T) {
	root := "../../testdata/projects/pg-golang-migrate"
	out := t.TempDir()

	code, stdout, stderr := run("analyze", "--root", root, "--out", out)
	if code != ExitFindings {
		t.Fatalf("fixture has high findings; code=%d stderr=%s", code, stderr)
	}
	for _, f := range []string{"report.json", "report.md", "ai-tasks.json"} {
		if _, err := os.Stat(filepath.Join(out, f)); err != nil {
			t.Errorf("%s not written: %v (stdout: %s)", f, err, stdout)
		}
	}

	if code, _, _ := run("analyze", "--root", root, "--out", out, "--fail-on", "never"); code != ExitOK {
		t.Fatalf("--fail-on never must exit 0, got %d", code)
	}
	if code, _, _ := run("analyze", "--root", root, "--dialect", "oracle"); code != ExitUsage {
		t.Fatalf("bad dialect must be a usage error, got %d", code)
	}
}
