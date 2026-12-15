package engine

import (
	"bytes"
	"context"
	"flag"
	"os"
	"path/filepath"
	"testing"

	"github.com/daminow/schemasweep/internal/aitask"
	"github.com/daminow/schemasweep/internal/config"
	"github.com/daminow/schemasweep/internal/report"
)

var update = flag.Bool("update", false, "rewrite golden files in testdata/projects/*/expected")

// TestGolden runs the full pipeline on every fixture project and compares
// report.json and ai-tasks.json byte for byte. Run with -update after an
// intentional output change and review the diff.
func TestGolden(t *testing.T) {
	projects, err := filepath.Glob("../../testdata/projects/*")
	if err != nil {
		t.Fatal(err)
	}
	if len(projects) == 0 {
		t.Fatal("no fixture projects found")
	}
	for _, dir := range projects {
		t.Run(filepath.Base(dir), func(t *testing.T) {
			abs, err := filepath.Abs(dir)
			if err != nil {
				t.Fatal(err)
			}
			cfg, err := config.Discover(abs)
			if err != nil {
				t.Fatal(err)
			}
			rep, err := Analyze(context.Background(), cfg, Options{})
			if err != nil {
				t.Fatal(err)
			}
			var got bytes.Buffer
			if err := report.WriteJSON(&got, rep); err != nil {
				t.Fatal(err)
			}
			compareGolden(t, filepath.Join(abs, "expected", "report.json"), got.Bytes())

			var tasks bytes.Buffer
			if err := report.WriteJSON(&tasks, aitask.Build(rep.Findings, cfg.Root, 3)); err != nil {
				t.Fatal(err)
			}
			compareGolden(t, filepath.Join(abs, "expected", "ai-tasks.json"), tasks.Bytes())
		})
	}
}

func compareGolden(t *testing.T, path string, got []byte) {
	t.Helper()
	if *update {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run: go test ./internal/engine -run TestGolden -update)", err)
	}
	want = bytes.ReplaceAll(want, []byte("\r\n"), []byte("\n"))
	if !bytes.Equal(got, want) {
		t.Errorf("%s differs from output; rerun with -update and review the diff\n--- got ---\n%s", path, got)
	}
}

func TestAnalyzeUnsupportedFormat(t *testing.T) {
	cfg := config.Default(t.TempDir())
	cfg.Migrations = []config.MigrationSource{{Path: ".", Format: "alembic"}}
	if _, err := Analyze(context.Background(), cfg, Options{}); err == nil {
		t.Fatal("unsupported format must be an error, not a silent empty report")
	}
}
