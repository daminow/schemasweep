// Package cli implements the schemasweep command line. It uses only the
// standard flag package so the binary stays small and dependency-free.
package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"text/tabwriter"
	"time"

	"github.com/daminow/schemasweep/internal/aitask"
	"github.com/daminow/schemasweep/internal/config"
	"github.com/daminow/schemasweep/internal/dialect"
	"github.com/daminow/schemasweep/internal/engine"
	"github.com/daminow/schemasweep/internal/finding"
	"github.com/daminow/schemasweep/internal/report"
	"github.com/daminow/schemasweep/internal/rules"
	"github.com/daminow/schemasweep/internal/sqlscan"
	"github.com/daminow/schemasweep/internal/version"
)

// Exit codes are part of the CI contract; see docs/ARCHITECTURE.md.
const (
	ExitOK       = 0
	ExitFindings = 1
	ExitUsage    = 2
	ExitError    = 3
)

const usage = `schemasweep — deterministic database and migration analyzer

Usage:
  schemasweep analyze [flags]      analyze migrations (and, later, a live database and code)
  schemasweep rules [--json]       list the rule catalog
  schemasweep split [flags] FILE   print the statements of a SQL file as JSON (debugging)
  schemasweep version              print the version

Run "schemasweep <command> -h" for command flags.
`

// Run executes the CLI and returns the process exit code.
func Run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return ExitUsage
	}
	var err error
	switch args[0] {
	case "analyze":
		return runAnalyze(ctx, args[1:], stdout, stderr)
	case "rules":
		err = runRules(args[1:], stdout)
	case "split":
		err = runSplit(args[1:], stdout)
	case "version", "--version", "-v":
		fmt.Fprintln(stdout, "schemasweep", version.Version)
	case "help", "-h", "--help":
		fmt.Fprint(stdout, usage)
	default:
		fmt.Fprintf(stderr, "unknown command %q\n\n%s", args[0], usage)
		return ExitUsage
	}
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return ExitOK
		}
		fmt.Fprintln(stderr, "error:", err)
		var ue usageError
		if errors.As(err, &ue) {
			return ExitUsage
		}
		return ExitError
	}
	return ExitOK
}

type usageError struct{ error }

func newFlagSet(name string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	return fs
}

func parseFlags(fs *flag.FlagSet, args []string) error {
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			fs.SetOutput(os.Stdout)
			fs.Usage()
			return err
		}
		return usageError{err}
	}
	return nil
}

func runAnalyze(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fs := newFlagSet("analyze")
	root := fs.String("root", ".", "project root")
	cfgPath := fs.String("config", "", "config file (default: <root>/schemasweep.yaml if present)")
	dialectFlag := fs.String("dialect", "", "override dialect: postgres, mysql, sqlite")
	migrations := fs.String("migrations", "", "migrations directory (overrides config)")
	format := fs.String("format", "auto", "migration format when --migrations is set")
	outDir := fs.String("out", "", "report directory (overrides config)")
	failOn := fs.String("fail-on", "", "exit 1 when a finding has at least this severity, or 'never'")
	stdoutJSON := fs.Bool("stdout", false, "print report.json to stdout instead of writing files")
	if err := parseFlags(fs, args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return ExitOK
		}
		fmt.Fprintln(stderr, "error:", err)
		return ExitUsage
	}

	cfg, err := loadConfig(*root, *cfgPath)
	if err != nil {
		fmt.Fprintln(stderr, "error:", err)
		return ExitUsage
	}
	if *dialectFlag != "" {
		cfg.DialectRaw = *dialectFlag
	}
	if *migrations != "" {
		cfg.Migrations = []config.MigrationSource{{Path: *migrations, Format: *format}}
	}
	if *outDir != "" {
		cfg.Report.OutDir = *outDir
	}
	if *failOn != "" {
		cfg.Report.FailOn = *failOn
	}
	if err := cfg.Validate(); err != nil {
		fmt.Fprintln(stderr, "error:", err)
		return ExitUsage
	}

	rep, err := engine.Analyze(ctx, cfg, engine.Options{Now: time.Now})
	if err != nil {
		fmt.Fprintln(stderr, "error:", err)
		return ExitError
	}

	if *stdoutJSON {
		if err := report.WriteJSON(stdout, rep); err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return ExitError
		}
	} else {
		written, err := writeOutputs(cfg, rep)
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return ExitError
		}
		fmt.Fprintf(stdout, "%d findings (%d need judgment) from %d migrations, %d statements\n",
			rep.Summary.Total, rep.Summary.NeedsAI, rep.Inputs.Migrations, rep.Inputs.Statements)
		for _, p := range written {
			fmt.Fprintln(stdout, "wrote", p)
		}
	}
	return exitFor(rep, cfg.Report.FailOn)
}

func loadConfig(root, path string) (*config.Config, error) {
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	if path != "" {
		return config.Load(path)
	}
	return config.Discover(absRoot)
}

func writeOutputs(cfg *config.Config, rep *report.Report) ([]string, error) {
	dir := cfg.Abs(cfg.Report.OutDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	var written []string
	write := func(name string, fn func(io.Writer) error) error {
		p := filepath.Join(dir, name)
		f, err := os.Create(p)
		if err != nil {
			return err
		}
		if err := fn(f); err != nil {
			f.Close()
			return err
		}
		if err := f.Close(); err != nil {
			return err
		}
		written = append(written, p)
		return nil
	}
	for _, format := range cfg.Report.Formats {
		var err error
		switch format {
		case "json":
			err = write("report.json", func(w io.Writer) error { return report.WriteJSON(w, rep) })
		case "markdown":
			err = write("report.md", func(w io.Writer) error { return report.WriteMarkdown(w, rep) })
		case "ai-tasks":
			tasks := aitask.Build(rep.Findings, cfg.Root, 6)
			err = write("ai-tasks.json", func(w io.Writer) error { return report.WriteJSON(w, tasks) })
		case "sarif":
			err = errors.New("sarif output is not implemented yet")
		}
		if err != nil {
			return written, err
		}
	}
	return written, nil
}

func exitFor(rep *report.Report, failOn string) int {
	if failOn == "never" {
		return ExitOK
	}
	threshold, err := finding.ParseSeverity(failOn)
	if err != nil {
		return ExitOK
	}
	if m, ok := rep.MaxSeverity(); ok && m >= threshold {
		return ExitFindings
	}
	return ExitOK
}

func runRules(args []string, stdout io.Writer) error {
	fs := newFlagSet("rules")
	asJSON := fs.Bool("json", false, "print JSON")
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	all := rules.All()
	if *asJSON {
		return report.WriteJSON(stdout, all)
	}
	tw := tabwriter.NewWriter(stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "ID\tSEVERITY\tCATEGORY\tSTATUS\tTITLE")
	for _, m := range all {
		status := "planned"
		if m.Implemented {
			status = "ready"
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n", m.ID, m.Severity, m.Category, status, m.Title)
	}
	return tw.Flush()
}

func runSplit(args []string, stdout io.Writer) error {
	fs := newFlagSet("split")
	d := fs.String("dialect", "postgres", "dialect: postgres, mysql, sqlite")
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return usageError{errors.New("split needs exactly one FILE")}
	}
	dl, err := dialect.Parse(*d)
	if err != nil {
		return usageError{err}
	}
	data, err := os.ReadFile(fs.Arg(0))
	if err != nil {
		return err
	}
	stmts, diags := sqlscan.Split(string(data), dl)
	type out struct {
		Index int         `json:"index"`
		Start sqlscan.Pos `json:"start"`
		End   sqlscan.Pos `json:"end"`
		Text  string      `json:"text"`
	}
	res := struct {
		Statements  []out                `json:"statements"`
		Diagnostics []sqlscan.Diagnostic `json:"diagnostics"`
	}{Statements: []out{}, Diagnostics: diags}
	for _, s := range stmts {
		res.Statements = append(res.Statements, out{s.Index, s.Start, s.End, s.Text})
	}
	if res.Diagnostics == nil {
		res.Diagnostics = []sqlscan.Diagnostic{}
	}
	return report.WriteJSON(stdout, res)
}
