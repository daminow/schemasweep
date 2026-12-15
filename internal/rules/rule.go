// Package rules holds the deterministic checks. A rule reads a Context and
// returns findings; it never touches the network, a database or an LLM.
// Every rule ID must be documented in docs/RULES.md (enforced by a test).
package rules

import (
	"fmt"
	"sort"

	"github.com/daminow/schemasweep/internal/config"
	"github.com/daminow/schemasweep/internal/dialect"
	"github.com/daminow/schemasweep/internal/finding"
	"github.com/daminow/schemasweep/internal/migrate"
	"github.com/daminow/schemasweep/internal/model"
)

// Input names a piece of analysis data a rule depends on. The engine skips
// a rule, and says so in the report, when an input is unavailable.
type Input string

const (
	InputMigrations Input = "migrations"
	InputSchema     Input = "schema"
	InputLive       Input = "live_schema"
	InputStats      Input = "stats"
	InputUsage      Input = "usage"
)

// Meta describes a rule for docs, the `rules` command and reports.
type Meta struct {
	ID          string            `json:"id"`
	Title       string            `json:"title"`
	Category    finding.Category  `json:"category"`
	Severity    finding.Severity  `json:"default_severity"`
	Requires    []Input           `json:"requires"`
	Dialects    []dialect.Dialect `json:"dialects,omitempty"`
	Implemented bool              `json:"implemented"`
}

// Context is everything a rule may read. Fields are nil when the
// corresponding input was not produced in this run.
type Context struct {
	Config     *config.Config
	Dialect    dialect.Dialect
	Migrations []migrate.Migration
	// Schema is the schema obtained by replaying all up migrations.
	Schema *model.Schema
	// Live is the schema read from a running database.
	Live  *model.Schema
	Stats *model.Stats
}

// Has reports whether in is available.
func (c *Context) Has(in Input) bool {
	switch in {
	case InputMigrations:
		return len(c.Migrations) > 0
	case InputSchema:
		return c.Schema != nil
	case InputLive:
		return c.Live != nil
	case InputStats:
		return c.Stats != nil && c.Stats.Available
	}
	return false
}

// Check is a rule implementation. It fills RuleID-independent fields only;
// the engine stamps ID, title, category, severity and fingerprint.
type Check func(ctx *Context) []finding.Finding

type entry struct {
	meta  Meta
	check Check
}

var catalog = map[string]*entry{}

// define registers rule metadata. Planned rules are defined without a check
// so the catalog and docs list the full roadmap.
func define(m Meta, c Check) {
	if _, dup := catalog[m.ID]; dup {
		panic(fmt.Sprintf("rule %s defined twice", m.ID))
	}
	m.Implemented = c != nil
	catalog[m.ID] = &entry{meta: m, check: c}
}

// All returns every rule's metadata sorted by ID.
func All() []Meta {
	out := make([]Meta, 0, len(catalog))
	for _, e := range catalog {
		out = append(out, e.meta)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// Skipped explains why a rule did not run.
type Skipped struct {
	RuleID string `json:"rule_id"`
	Reason string `json:"reason"`
}

// Run executes every implemented, enabled rule whose inputs are available.
func Run(ctx *Context) ([]finding.Finding, []Skipped) {
	disabled := map[string]bool{}
	overrides := map[string]finding.Severity{}
	if ctx.Config != nil {
		for _, id := range ctx.Config.Rules.Disable {
			disabled[id] = true
		}
		for id, s := range ctx.Config.Rules.Severity {
			if sev, err := finding.ParseSeverity(s); err == nil {
				overrides[id] = sev
			}
		}
	}

	var (
		out     []finding.Finding
		skipped []Skipped
	)
	for _, m := range All() {
		e := catalog[m.ID]
		switch {
		case e.check == nil:
			continue
		case disabled[m.ID]:
			skipped = append(skipped, Skipped{m.ID, "disabled in config"})
			continue
		case !dialectMatches(m.Dialects, ctx.Dialect):
			skipped = append(skipped, Skipped{m.ID, "not applicable to dialect " + ctx.Dialect.String()})
			continue
		}
		if missing := missingInput(ctx, m.Requires); missing != "" {
			skipped = append(skipped, Skipped{m.ID, "input unavailable: " + string(missing)})
			continue
		}
		for _, f := range e.check(ctx) {
			f.RuleID = m.ID
			if f.Title == "" {
				f.Title = m.Title
			}
			f.Category = m.Category
			f.Severity = m.Severity
			if s, ok := overrides[m.ID]; ok {
				f.Severity = s
			}
			if f.Confidence == "" {
				f.Confidence = finding.ConfidenceHigh
			}
			f.Fingerprint = f.ComputeFingerprint()
			out = append(out, f)
		}
	}
	finding.Sort(out)
	return out, skipped
}

func dialectMatches(ds []dialect.Dialect, d dialect.Dialect) bool {
	if len(ds) == 0 || d == dialect.Unknown {
		return true
	}
	for _, x := range ds {
		if x == d {
			return true
		}
	}
	return false
}

func missingInput(ctx *Context, req []Input) Input {
	for _, in := range req {
		if !ctx.Has(in) {
			return in
		}
	}
	return ""
}
