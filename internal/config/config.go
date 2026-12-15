// Package config loads schemasweep.yaml. Connection strings are never read
// from the file itself, only the name of the environment variable holding
// them, so the config can be committed safely.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"go.yaml.in/yaml/v3"

	"github.com/daminow/schemasweep/internal/dialect"
	"github.com/daminow/schemasweep/internal/finding"
)

// FileName is the default config file looked up in the project root.
const FileName = "schemasweep.yaml"

// CurrentVersion is the only config version this build understands.
const CurrentVersion = 1

// Config is the parsed configuration with defaults applied.
type Config struct {
	Version    int               `yaml:"version"`
	Dialect    dialect.Dialect   `yaml:"-"`
	DialectRaw string            `yaml:"dialect"`
	Migrations []MigrationSource `yaml:"migrations"`
	Database   Database          `yaml:"database"`
	Code       Code              `yaml:"code"`
	Rules      Rules             `yaml:"rules"`
	Report     Report            `yaml:"report"`

	// Root is the directory paths in the config are relative to. It is the
	// directory containing the config file, or the working directory.
	Root string `yaml:"-"`
}

// MigrationSource is one migrations directory.
type MigrationSource struct {
	Path   string `yaml:"path"`
	Format string `yaml:"format"`
}

// Database configures live inspection. It is optional: without it only
// static analysis runs.
type Database struct {
	DSNEnv  string   `yaml:"dsn_env"`
	Schemas []string `yaml:"schemas"`
	// StatementTimeout bounds every catalog query, e.g. "30s".
	StatementTimeout string `yaml:"statement_timeout"`
}

// Code configures the usage scanner.
type Code struct {
	Paths   []string `yaml:"paths"`
	Exclude []string `yaml:"exclude"`
}

// Rules tunes rule selection.
type Rules struct {
	Disable  []string          `yaml:"disable"`
	Severity map[string]string `yaml:"severity"`
}

// Report configures outputs.
type Report struct {
	OutDir  string   `yaml:"out_dir"`
	Formats []string `yaml:"formats"`
	FailOn  string   `yaml:"fail_on"`
	// Baseline is a previous report.json; findings whose fingerprint is in
	// it are reported as known and do not fail the run.
	Baseline string `yaml:"baseline"`
}

// KnownFormats lists accepted migration formats. "auto" detects by layout.
var KnownFormats = []string{
	"auto", "golang-migrate", "goose", "dbmate", "flyway", "sqlfiles",
	"prisma", "knex", "typeorm", "drizzle", "sequelize", "alembic", "django",
}

// KnownReportFormats lists accepted report formats.
var KnownReportFormats = []string{"json", "markdown", "sarif", "ai-tasks"}

// Default returns the configuration used when no file exists.
func Default(root string) *Config {
	c := &Config{Version: CurrentVersion, Root: root}
	c.applyDefaults()
	return c
}

// Load reads path. A missing file is an error; use Discover for optional
// lookup.
func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	return Parse(data, filepath.Dir(abs))
}

// Discover loads root/schemasweep.yaml when present and defaults otherwise.
func Discover(root string) (*Config, error) {
	p := filepath.Join(root, FileName)
	if _, err := os.Stat(p); errors.Is(err, os.ErrNotExist) {
		return Default(root), nil
	}
	return Load(p)
}

// Parse decodes and validates a config document.
func Parse(data []byte, root string) (*Config, error) {
	c := &Config{}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(c); err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}
	c.Root = root
	c.applyDefaults()
	if err := c.Validate(); err != nil {
		return nil, err
	}
	return c, nil
}

func (c *Config) applyDefaults() {
	if c.Version == 0 {
		c.Version = CurrentVersion
	}
	for i := range c.Migrations {
		if c.Migrations[i].Format == "" {
			c.Migrations[i].Format = "auto"
		}
	}
	if len(c.Code.Paths) == 0 {
		c.Code.Paths = []string{"."}
	}
	if c.Database.DSNEnv == "" {
		c.Database.DSNEnv = "DATABASE_URL"
	}
	if c.Database.StatementTimeout == "" {
		c.Database.StatementTimeout = "30s"
	}
	if c.Report.OutDir == "" {
		c.Report.OutDir = ".schemasweep"
	}
	if len(c.Report.Formats) == 0 {
		c.Report.Formats = []string{"json", "markdown", "ai-tasks"}
	}
	if c.Report.FailOn == "" {
		c.Report.FailOn = "high"
	}
}

// Validate reports the first invalid setting.
func (c *Config) Validate() error {
	if c.Version != CurrentVersion {
		return fmt.Errorf("config version %d is not supported (want %d)", c.Version, CurrentVersion)
	}
	d, err := dialect.Parse(c.DialectRaw)
	if err != nil {
		return err
	}
	c.Dialect = d
	for _, m := range c.Migrations {
		if m.Path == "" {
			return errors.New("migrations: path is required")
		}
		if !contains(KnownFormats, m.Format) {
			return fmt.Errorf("migrations %s: unknown format %q", m.Path, m.Format)
		}
	}
	for _, f := range c.Report.Formats {
		if !contains(KnownReportFormats, f) {
			return fmt.Errorf("report: unknown format %q", f)
		}
	}
	if _, err := finding.ParseSeverity(c.Report.FailOn); err != nil && c.Report.FailOn != "never" {
		return fmt.Errorf("report.fail_on: %w", err)
	}
	for id, s := range c.Rules.Severity {
		if _, err := finding.ParseSeverity(s); err != nil {
			return fmt.Errorf("rules.severity.%s: %w", id, err)
		}
	}
	return nil
}

// Abs resolves a config-relative path.
func (c *Config) Abs(p string) string {
	if filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(c.Root, p)
}

func contains(list []string, v string) bool {
	for _, s := range list {
		if s == v {
			return true
		}
	}
	return false
}
