package aitask

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/daminow/schemasweep/internal/finding"
)

func TestNoFixMeansNoAcceptFix(t *testing.T) {
	file := Build([]finding.Finding{{RuleID: "SCH002", Confidence: finding.ConfidenceMedium, Fingerprint: "x"}}, t.TempDir(), 0)
	for _, a := range file.Tasks[0].Allowed {
		if a == ActionAcceptFix {
			t.Fatal("accept_fix offered without a proposed fix")
		}
	}
}

func TestBuildAndValidate(t *testing.T) {
	root := t.TempDir()
	body := "line1\nline2\nline3\nline4\nline5\n"
	if err := os.WriteFile(filepath.Join(root, "a.sql"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	fs := []finding.Finding{
		{RuleID: "MIG005", Title: "Dup", Message: "m", Confidence: finding.ConfidenceMedium, Fingerprint: "abc",
			Locations: []finding.Location{{File: "a.sql", Line: 3}}},
		{RuleID: "MIG001", Confidence: finding.ConfidenceHigh, Fingerprint: "def"},
		{RuleID: "USE001", Confidence: finding.ConfidenceLow, Fingerprint: "ghi"},
	}
	file := Build(fs, root, 1)
	if len(file.Tasks) != 2 {
		t.Fatalf("high-confidence findings must not become tasks; got %d", len(file.Tasks))
	}
	if got := file.Tasks[0].Allowed; len(got) != 3 || got[0] != ActionKeep {
		t.Fatalf("MIG005 must use its rule-specific actions, got %v", got)
	}
	sn := file.Tasks[0].Snippets
	if len(sn) != 1 || sn[0].StartLine != 2 || sn[0].Text != "line2\nline3\nline4\n" {
		t.Fatalf("snippet = %+v", sn)
	}

	ok := []Decision{
		{TaskID: "task-abc", Action: ActionKeep, Rationale: "intentional re-run"},
		{TaskID: "task-ghi", Action: ActionKeep, Rationale: "read via raw SQL in reports"},
	}
	if err := Validate(file, ok); err != nil {
		t.Fatalf("valid decisions rejected: %v", err)
	}

	bad := []Decision{
		{TaskID: "task-zzz", Action: ActionReject, Rationale: "x"},
		{TaskID: "task-abc", Action: ActionDrop, Rationale: "x"},
		{TaskID: "task-ghi", Action: ActionKeep},
		{TaskID: "task-ghi", Action: ActionKeep, Rationale: "again", Up: []string{"DROP TABLE x"}},
	}
	err := Validate(file, bad)
	if err == nil {
		t.Fatal("invalid decisions accepted")
	}
	for _, want := range []string{"unknown task", "not allowed", "rationale is required", "answered twice"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not mention %q", err, want)
		}
	}
}
