// Package finding defines the result type every rule produces. It is the
// contract between analysis, report writers and the AI task export, so its
// JSON shape is versioned through report.SchemaVersion.
package finding

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
)

// Severity orders findings by how much damage ignoring them can cause.
type Severity int

const (
	Info Severity = iota
	Low
	Medium
	High
	Critical
)

var severityNames = [...]string{"info", "low", "medium", "high", "critical"}

func (s Severity) String() string {
	if s < Info || s > Critical {
		return fmt.Sprintf("severity(%d)", int(s))
	}
	return severityNames[s]
}

// ParseSeverity is the inverse of String.
func ParseSeverity(s string) (Severity, error) {
	for i, n := range severityNames {
		if strings.EqualFold(s, n) {
			return Severity(i), nil
		}
	}
	return Info, fmt.Errorf("unknown severity %q", s)
}

func (s Severity) MarshalText() ([]byte, error) { return []byte(s.String()), nil }

func (s *Severity) UnmarshalText(b []byte) error {
	v, err := ParseSeverity(string(b))
	if err != nil {
		return err
	}
	*s = v
	return nil
}

// Confidence states how certain the deterministic evidence is. Only High
// findings may carry an automatically proposed fix; Medium and Low ones are
// exported as AI tasks for a judgment call.
type Confidence string

const (
	ConfidenceHigh   Confidence = "high"
	ConfidenceMedium Confidence = "medium"
	ConfidenceLow    Confidence = "low"
)

// Category groups rules in reports.
type Category string

const (
	CategoryMigrations  Category = "migrations"
	CategorySchema      Category = "schema"
	CategoryUsage       Category = "usage"
	CategoryPerformance Category = "performance"
	CategorySafety      Category = "safety"
)

// Location points at the evidence. File paths are slash-separated and
// relative to the project root so reports are identical on every OS.
type Location struct {
	File   string `json:"file,omitempty"`
	Line   int    `json:"line,omitempty"`
	Column int    `json:"column,omitempty"`
	// Object is the qualified database object, e.g. "public.users.email".
	Object string `json:"object,omitempty"`
}

// Fix is a proposed change. It is never applied by schemasweep itself.
type Fix struct {
	Description string   `json:"description"`
	Up          []string `json:"up,omitempty"`
	Down        []string `json:"down,omitempty"`
	// Safe is true only when Up can run on a live database without locking
	// or data loss risk beyond what Description states.
	Safe bool `json:"safe"`
}

// Finding is one detected problem.
type Finding struct {
	RuleID      string            `json:"rule_id"`
	Title       string            `json:"title"`
	Message     string            `json:"message"`
	Severity    Severity          `json:"severity"`
	Confidence  Confidence        `json:"confidence"`
	Category    Category          `json:"category"`
	Locations   []Location        `json:"locations,omitempty"`
	Evidence    map[string]string `json:"evidence,omitempty"`
	Fix         *Fix              `json:"fix,omitempty"`
	Fingerprint string            `json:"fingerprint"`
}

// NeedsJudgment reports whether the finding must go to the AI task list
// instead of being acted on mechanically.
func (f *Finding) NeedsJudgment() bool { return f.Confidence != ConfidenceHigh }

// ComputeFingerprint derives a stable identifier from the rule, the objects
// and the files involved. Line numbers are excluded on purpose: they move
// whenever unrelated code is edited, and baselines must survive that.
func (f *Finding) ComputeFingerprint() string {
	parts := make([]string, 0, len(f.Locations)+1)
	for _, l := range f.Locations {
		parts = append(parts, l.File+"\x00"+l.Object)
	}
	sort.Strings(parts)
	h := sha256.New()
	h.Write([]byte(f.RuleID))
	for _, p := range parts {
		h.Write([]byte{0})
		h.Write([]byte(p))
	}
	return hex.EncodeToString(h.Sum(nil))[:16]
}

// Sort orders findings deterministically: severity desc, then rule, then
// first location.
func Sort(fs []Finding) {
	sort.SliceStable(fs, func(i, j int) bool {
		a, b := &fs[i], &fs[j]
		if a.Severity != b.Severity {
			return a.Severity > b.Severity
		}
		if a.RuleID != b.RuleID {
			return a.RuleID < b.RuleID
		}
		la, lb := firstLoc(a), firstLoc(b)
		if la.File != lb.File {
			return la.File < lb.File
		}
		if la.Line != lb.Line {
			return la.Line < lb.Line
		}
		return la.Object < lb.Object
	})
}

func firstLoc(f *Finding) Location {
	if len(f.Locations) == 0 {
		return Location{}
	}
	return f.Locations[0]
}
