// Package engine wires the pipeline: load inputs, run rules, build the
// report. It is the only place that knows the order of stages.
package engine

import (
	"context"
	"fmt"
	"time"

	"github.com/daminow/schemasweep/internal/config"
	"github.com/daminow/schemasweep/internal/finding"
	"github.com/daminow/schemasweep/internal/migrate"
	"github.com/daminow/schemasweep/internal/report"
	"github.com/daminow/schemasweep/internal/rules"
	"github.com/daminow/schemasweep/internal/version"
)

// Options tune a run.
type Options struct {
	// Now stamps the report; nil leaves GeneratedAt empty, which golden
	// tests rely on.
	Now func() time.Time
}

// Analyze runs every available stage for cfg.
func Analyze(ctx context.Context, cfg *config.Config, opt Options) (*report.Report, error) {
	r := &report.Report{
		SchemaVersion: report.SchemaVersion,
		Tool:          report.Tool{Name: "schemasweep", Version: version.Version},
		Project:       report.Project{Dialect: cfg.Dialect.String()},
	}
	if opt.Now != nil {
		r.GeneratedAt = opt.Now().UTC()
	}

	rc := &rules.Context{Config: cfg, Dialect: cfg.Dialect}
	for _, ms := range cfg.Migrations {
		dir := cfg.Abs(ms.Path)
		var (
			src migrate.Source
			err error
		)
		if ms.Format == "auto" {
			src, err = migrate.DetectFormat(dir)
		} else if s, ok := migrate.Lookup(ms.Format); ok {
			src = s
		} else {
			err = fmt.Errorf("migrations %s: format %q is not supported yet (available: %v)", ms.Path, ms.Format, migrate.Formats())
		}
		if err != nil {
			return nil, err
		}
		migs, err := migrate.Load(ctx, src, cfg.Root, dir, cfg.Dialect)
		if err != nil {
			return nil, fmt.Errorf("load migrations %s: %w", ms.Path, err)
		}
		r.Inputs.MigrationSources = append(r.Inputs.MigrationSources, ms.Path+" ("+src.Format()+")")
		rc.Migrations = append(rc.Migrations, migs...)
	}
	countInputs(&r.Inputs, rc.Migrations)

	r.Findings, r.Skipped = rules.Run(rc)
	if r.Findings == nil {
		r.Findings = []finding.Finding{}
	}
	r.Summarize()
	return r, nil
}

func countInputs(in *report.Inputs, migs []migrate.Migration) {
	in.Migrations = len(migs)
	for i := range migs {
		for _, s := range []*migrate.Script{migs[i].Up, migs[i].Down} {
			if s == nil {
				continue
			}
			in.Scripts++
			in.Statements += len(s.Statements)
			in.Bytes += int64(s.Bytes)
		}
	}
}
