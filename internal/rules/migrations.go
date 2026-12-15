package rules

import (
	"fmt"
	"strings"

	"github.com/daminow/schemasweep/internal/finding"
	"github.com/daminow/schemasweep/internal/migrate"
	"github.com/daminow/schemasweep/internal/sqlscan"
)

func scriptLoc(s *migrate.Script, line int) finding.Location {
	return finding.Location{File: s.Path, Line: s.Line(line)}
}

func checkDuplicateVersion(ctx *Context) []finding.Finding {
	byVersion := map[string][]*migrate.Migration{}
	var order []string
	for i := range ctx.Migrations {
		m := &ctx.Migrations[i]
		key := trimLeadingZeros(m.Version)
		if _, seen := byVersion[key]; !seen {
			order = append(order, key)
		}
		byVersion[key] = append(byVersion[key], m)
	}
	var out []finding.Finding
	for _, v := range order {
		ms := byVersion[v]
		if len(ms) < 2 {
			continue
		}
		f := finding.Finding{
			Message: fmt.Sprintf("version %s is used by %d migrations; tools apply only one of them or fail", ms[0].Version, len(ms)),
			Fix: &finding.Fix{
				Description: "Renumber all but the oldest migration to a new, unused version.",
			},
		}
		ids := make([]string, 0, len(ms))
		for _, m := range ms {
			ids = append(ids, m.ID())
			if m.Up != nil {
				f.Locations = append(f.Locations, finding.Location{File: m.Up.Path, Line: 1})
			}
		}
		f.Evidence = map[string]string{"migrations": strings.Join(ids, ", ")}
		out = append(out, f)
	}
	return out
}

// checkDuplicateStatement reports up-statements whose normalized form occurs
// in more than one place. Transaction control and session settings repeat
// legitimately and are ignored. Confidence is medium: a repeat can be an
// intentional re-run after a revert, which needs a judgment call.
func checkDuplicateStatement(ctx *Context) []finding.Finding {
	type occ struct {
		script *migrate.Script
		stmt   *sqlscan.Statement
	}
	seen := map[string][]occ{}
	var order []string
	for i := range ctx.Migrations {
		up := ctx.Migrations[i].Up
		if up == nil {
			continue
		}
		for j := range up.Statements {
			st := &up.Statements[j]
			if isBoilerplate(st) {
				continue
			}
			key := sqlscan.Normalize(st)
			if _, ok := seen[key]; !ok {
				order = append(order, key)
			}
			seen[key] = append(seen[key], occ{up, st})
		}
	}
	var out []finding.Finding
	for _, key := range order {
		occs := seen[key]
		if len(occs) < 2 {
			continue
		}
		f := finding.Finding{
			Message:    fmt.Sprintf("the same statement runs %d times: %s", len(occs), truncate(key, 120)),
			Confidence: finding.ConfidenceMedium,
			Evidence:   map[string]string{"normalized": key},
		}
		for _, o := range occs {
			f.Locations = append(f.Locations, scriptLoc(o.script, o.stmt.Start.Line))
		}
		out = append(out, f)
	}
	return out
}

func checkLexerDiagnostics(ctx *Context) []finding.Finding {
	var out []finding.Finding
	for i := range ctx.Migrations {
		m := &ctx.Migrations[i]
		for _, s := range []*migrate.Script{m.Up, m.Down} {
			if s == nil {
				continue
			}
			for _, d := range s.Diagnostics {
				out = append(out, finding.Finding{
					Message:   d.Message,
					Locations: []finding.Location{{File: s.Path, Line: s.Line(d.Pos.Line), Column: d.Pos.Col}},
				})
			}
		}
	}
	return out
}

func checkEmptyMigration(ctx *Context) []finding.Finding {
	var out []finding.Finding
	for i := range ctx.Migrations {
		m := &ctx.Migrations[i]
		if m.Up == nil || len(m.Up.Statements) > 0 {
			continue
		}
		out = append(out, finding.Finding{
			Message:   fmt.Sprintf("migration %s contains no statements", m.ID()),
			Locations: []finding.Location{{File: m.Up.Path, Line: 1}},
			Fix: &finding.Fix{
				Description: "Delete the migration if it was never applied anywhere; otherwise keep it, since tools track applied versions.",
			},
		})
	}
	return out
}

func isBoilerplate(st *sqlscan.Statement) bool {
	switch st.Word(0) {
	case "BEGIN", "COMMIT", "ROLLBACK", "START", "SET", "USE", "PRAGMA", "SAVEPOINT", "RELEASE":
		return true
	}
	return len(st.Tokens) > 0 && st.Tokens[0].Kind == sqlscan.KindExecComment
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}

func trimLeadingZeros(s string) string {
	for len(s) > 1 && s[0] == '0' {
		s = s[1:]
	}
	return s
}
