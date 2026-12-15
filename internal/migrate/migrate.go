// Package migrate discovers migration files for the supported tools and
// turns them into an ordered list of parsed migrations. Formats are adapters
// behind the Source interface; everything downstream is format-agnostic.
package migrate

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"sync"

	"github.com/daminow/schemasweep/internal/dialect"
	"github.com/daminow/schemasweep/internal/sqlscan"
)

// Migration is one logical migration with optional up and down scripts.
type Migration struct {
	// Version is the ordering key exactly as written by the tool, e.g.
	// "20240101120000" or "0003".
	Version string  `json:"version"`
	Name    string  `json:"name"`
	Format  string  `json:"format"`
	Up      *Script `json:"up,omitempty"`
	Down    *Script `json:"down,omitempty"`
}

// ID is a human-readable identifier used in reports.
func (m *Migration) ID() string {
	if m.Name == "" {
		return m.Version
	}
	return m.Version + "_" + m.Name
}

// Script is the parsed content of one direction of a migration.
type Script struct {
	// Path is slash-separated and relative to the project root.
	Path        string               `json:"path"`
	Statements  []sqlscan.Statement  `json:"-"`
	Diagnostics []sqlscan.Diagnostic `json:"diagnostics,omitempty"`
	Bytes       int                  `json:"bytes"`
	// FirstLine maps statement lines back to the file when a format embeds
	// several sections in one file (goose, dbmate): statement line + FirstLine - 1.
	FirstLine int `json:"-"`
}

// Line converts a statement-relative line to a file line.
func (s *Script) Line(stmtLine int) int {
	if s.FirstLine <= 1 {
		return stmtLine
	}
	return stmtLine + s.FirstLine - 1
}

// Source is a migration tool adapter.
type Source interface {
	// Format is the config name, e.g. "golang-migrate".
	Format() string
	// Detect reports whether dir looks like this tool's layout.
	Detect(dir string) (bool, error)
	// Discover lists migrations in dir without reading SQL bodies; Load
	// fills them in. root is used to make paths relative.
	Discover(root, dir string) ([]Migration, []pendingScript, error)
}

// pendingScript is a file to read and split, and where to store the result.
// Adapters must build these only after the migration slice is final:
// target points into it.
type pendingScript struct {
	abs    string
	rel    string
	target **Script
	// section optionally extracts one direction from a multi-section file
	// and returns it with the 1-based line it starts on.
	section func(string) (string, int)
}

var registry = map[string]Source{}

func register(s Source) { registry[s.Format()] = s }

// Formats lists registered adapters in sorted order.
func Formats() []string {
	out := make([]string, 0, len(registry))
	for k := range registry {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// Lookup returns the adapter for format.
func Lookup(format string) (Source, bool) {
	s, ok := registry[format]
	return s, ok
}

// DetectFormat returns the first adapter whose layout matches dir.
func DetectFormat(dir string) (Source, error) {
	for _, f := range Formats() {
		ok, err := registry[f].Detect(dir)
		if err != nil {
			return nil, err
		}
		if ok {
			return registry[f], nil
		}
	}
	return nil, fmt.Errorf("%s: no supported migration layout detected (supported: %v)", dir, Formats())
}

// Load discovers and parses all migrations in dir. Files are read and split
// concurrently; the result order is the migration order.
func Load(ctx context.Context, src Source, root, dir string, d dialect.Dialect) ([]Migration, error) {
	migs, pending, err := src.Discover(root, dir)
	if err != nil {
		return nil, err
	}
	if err := parseAll(ctx, pending, d); err != nil {
		return nil, err
	}
	return migs, nil
}

func parseAll(ctx context.Context, pending []pendingScript, d dialect.Dialect) error {
	var (
		wg       sync.WaitGroup
		mu       sync.Mutex
		firstErr error
		sem      = make(chan struct{}, runtime.GOMAXPROCS(0))
	)
	for i := range pending {
		if err := ctx.Err(); err != nil {
			firstErr = err
			break
		}
		p := pending[i]
		sem <- struct{}{}
		wg.Add(1)
		go func() {
			defer func() { <-sem; wg.Done() }()
			data, err := os.ReadFile(p.abs)
			if err != nil {
				mu.Lock()
				if firstErr == nil {
					firstErr = err
				}
				mu.Unlock()
				return
			}
			text, firstLine := string(data), 1
			if p.section != nil {
				text, firstLine = p.section(text)
			}
			stmts, diags := sqlscan.Split(text, d)
			*p.target = &Script{Path: p.rel, Statements: stmts, Diagnostics: diags, Bytes: len(data), FirstLine: firstLine}
		}()
	}
	wg.Wait()
	mu.Lock()
	defer mu.Unlock()
	return firstErr
}

// relPath makes p relative to root with forward slashes, so reports are
// identical across operating systems.
func relPath(root, p string) string {
	if r, err := filepath.Rel(root, p); err == nil {
		return filepath.ToSlash(r)
	}
	return filepath.ToSlash(p)
}

// compareVersions orders numeric versions of any length without parsing
// them into integers, which would overflow on 14+ digit timestamps.
// Non-numeric versions fall back to string order.
func compareVersions(a, b string) int {
	an, bn := isNumeric(a), isNumeric(b)
	if an && bn {
		a, b = trimZeros(a), trimZeros(b)
		if len(a) != len(b) {
			if len(a) < len(b) {
				return -1
			}
			return 1
		}
	}
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

func isNumeric(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func trimZeros(s string) string {
	for len(s) > 1 && s[0] == '0' {
		s = s[1:]
	}
	return s
}

// sortMigrations orders by version, then name, keeping duplicates so that
// rules can report them.
func sortMigrations(ms []Migration) {
	sort.SliceStable(ms, func(i, j int) bool {
		if c := compareVersions(ms[i].Version, ms[j].Version); c != 0 {
			return c < 0
		}
		return ms[i].Name < ms[j].Name
	})
}
