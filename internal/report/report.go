// Package report renders analysis results. The JSON form is the stable
// machine contract (see docs/report.schema.json); Markdown is for humans.
package report

import (
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"
	"time"

	"github.com/daminow/schemasweep/internal/finding"
	"github.com/daminow/schemasweep/internal/rules"
)

// SchemaVersion of report.json. Bump on incompatible changes and update
// docs/report.schema.json in the same commit.
const SchemaVersion = "1"

// Report is the full analysis result.
type Report struct {
	SchemaVersion string            `json:"schema_version"`
	Tool          Tool              `json:"tool"`
	GeneratedAt   time.Time         `json:"generated_at,omitzero"`
	Project       Project           `json:"project"`
	Inputs        Inputs            `json:"inputs"`
	Summary       Summary           `json:"summary"`
	Findings      []finding.Finding `json:"findings"`
	Skipped       []rules.Skipped   `json:"skipped_rules,omitempty"`
}

// Tool identifies the producer.
type Tool struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// Project describes what was analyzed.
type Project struct {
	Dialect string `json:"dialect"`
}

// Inputs counts what the analysis consumed.
type Inputs struct {
	MigrationSources []string `json:"migration_sources,omitempty"`
	Migrations       int      `json:"migrations"`
	Scripts          int      `json:"scripts"`
	Statements       int      `json:"statements"`
	Bytes            int64    `json:"bytes"`
	LiveDatabase     bool     `json:"live_database"`
	CodeFiles        int      `json:"code_files"`
}

// Summary aggregates findings.
type Summary struct {
	Total      int            `json:"total"`
	BySeverity map[string]int `json:"by_severity"`
	ByRule     map[string]int `json:"by_rule"`
	NeedsAI    int            `json:"needs_judgment"`
}

// Summarize fills r.Summary from r.Findings.
func (r *Report) Summarize() {
	s := Summary{BySeverity: map[string]int{}, ByRule: map[string]int{}}
	for i := range r.Findings {
		f := &r.Findings[i]
		s.Total++
		s.BySeverity[f.Severity.String()]++
		s.ByRule[f.RuleID]++
		if f.NeedsJudgment() {
			s.NeedsAI++
		}
	}
	r.Summary = s
}

// MaxSeverity returns the highest severity present and whether any exists.
func (r *Report) MaxSeverity() (finding.Severity, bool) {
	if len(r.Findings) == 0 {
		return finding.Info, false
	}
	m := r.Findings[0].Severity
	for _, f := range r.Findings[1:] {
		if f.Severity > m {
			m = f.Severity
		}
	}
	return m, true
}

// WriteJSON writes indented JSON with a trailing newline.
func WriteJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(v)
}

// WriteMarkdown renders a human-readable summary.
func WriteMarkdown(w io.Writer, r *Report) error {
	var b strings.Builder
	fmt.Fprintf(&b, "# schemasweep report\n\n")
	fmt.Fprintf(&b, "Dialect: `%s` · Migrations: %d · Statements: %d · Findings: %d (needs judgment: %d)\n\n",
		r.Project.Dialect, r.Inputs.Migrations, r.Inputs.Statements, r.Summary.Total, r.Summary.NeedsAI)

	if len(r.Findings) == 0 {
		b.WriteString("No findings.\n")
	} else {
		b.WriteString("| Severity | Rule | Confidence | Location | Message |\n|---|---|---|---|---|\n")
		for i := range r.Findings {
			f := &r.Findings[i]
			fmt.Fprintf(&b, "| %s | %s | %s | %s | %s |\n",
				f.Severity, f.RuleID, f.Confidence, mdLocation(f), mdEscape(f.Message))
		}
	}

	if len(r.Skipped) > 0 {
		b.WriteString("\n## Skipped rules\n\n")
		skipped := append([]rules.Skipped(nil), r.Skipped...)
		sort.Slice(skipped, func(i, j int) bool { return skipped[i].RuleID < skipped[j].RuleID })
		for _, s := range skipped {
			fmt.Fprintf(&b, "- %s: %s\n", s.RuleID, s.Reason)
		}
	}
	_, err := io.WriteString(w, b.String())
	return err
}

func mdLocation(f *finding.Finding) string {
	if len(f.Locations) == 0 {
		return ""
	}
	l := f.Locations[0]
	s := l.File
	if l.Line > 0 {
		s = fmt.Sprintf("%s:%d", s, l.Line)
	}
	if l.Object != "" {
		s = strings.TrimSpace(s + " " + l.Object)
	}
	if n := len(f.Locations) - 1; n > 0 {
		s += fmt.Sprintf(" (+%d)", n)
	}
	return mdEscape(s)
}

func mdEscape(s string) string {
	return strings.NewReplacer("|", `\|`, "\n", " ", "\r", "").Replace(s)
}
