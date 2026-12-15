# Implementation plan

Status legend: `[x]` done and merged, `[ ]` open. Work top to bottom; a
phase may start only when the previous phase's exit criteria hold. Each task
lists the files to touch, what "done" means, and how it is verified. Every
task also implies the global definition of done in `AGENTS.md`.

Target release: **v0.1.0** = phases 0–8 complete. Phase 9 is the release.

---

## Phase 0 — Foundation (in repo)

- [x] Module layout, `cmd/schemasweep`, stdlib-only CLI (`analyze`, `rules`,
      `split`, `version`) with documented exit codes.
- [x] `dialect`: postgres/mysql/sqlite, identifier folding, lexical switches.
- [x] `sqlscan`: tolerant lexer and splitter (dollar quotes, nested comments,
      MySQL DELIMITER and executable comments, BEGIN…END bodies, SQLite
      brackets), normalization, fuzz test, benchmark.
- [x] `config`: schemasweep.yaml with strict decoding and validation.
- [x] `model`, `finding`, `rules` (catalog of all planned rules), `aitask`,
      `report` (JSON, Markdown), `engine`.
- [x] `migrate`: Source interface, parallel parsing, golang-migrate adapter.
- [x] Rules MIG001, MIG005, MIG011, MIG013.
- [x] Golden test harness over `testdata/projects/*`.
- [ ] **0.1 Lexer performance.** Make `sqlscan.Split` meet the budget in
      `docs/ARCHITECTURE.md` (≥ 150 MB/s, ≤ 1 alloc per 8 tokens): pre-size
      token slices from a byte-length estimate, reuse one backing array per
      file and sub-slice it per statement, avoid per-token `strings.ToUpper`
      (compare case-insensitively with a helper). Files: `internal/sqlscan/*`.
      Verify: `go test ./internal/sqlscan -bench Split -benchmem` before/after
      in the commit message; all sqlscan tests and 60 s of fuzzing pass.
- [ ] **0.2 JSON Schema for reports.** Write `docs/report.schema.json` (draft
      2020-12) for `report.Report` and `aitask.File`; add a test that
      validates every golden `expected/*.json` against it. Use a pure-Go
      validator (`github.com/santhosh-tekuri/jsonschema/v6` or newer; check
      the latest version with `go list -m -versions`) as a test-only dep.
- [ ] **0.3 SARIF 2.1.0 writer.** `internal/report/sarif.go`: one `run`, rules
      from the catalog with `shortDescription` and `helpUri` pointing at
      `docs/RULES.md#<id>`, results with `partialFingerprints`. Wire the
      `sarif` format in `internal/cli`. Verify: golden SARIF for the fixture;
      the golden validates against the official SARIF 2.1.0 JSON Schema in a
      test (schema file vendored under `testdata/schemas/`).
- [ ] **0.4 Baseline.** `report.baseline` path: load a previous report.json,
      mark findings whose fingerprint is present as `"baseline": true`,
      exclude them from `fail_on`, summarize new vs known. Verify: unit test
      plus CLI test with a baseline that makes the fixture exit 0.
- [ ] **0.5 `init` command.** Detect migration directories and formats
      (all registered adapters, common paths: `migrations`, `db/migrations`,
      `db/migrate`, `prisma/migrations`, `drizzle`, `alembic/versions`,
      `*/migrations` for Django apps, `src/migrations`), guess the dialect from
      config files (`docker-compose*.yml` images, `prisma/schema.prisma`
      provider, `.env.example` URL schemes, `drizzle.config.*`, `alembic.ini`),
      write `schemasweep.yaml` with comments. Never overwrite an existing file
      without `--force`. Verify: tests on fixture trees.
- [ ] **0.6 Report package tests.** Markdown escaping, `MaxSeverity`,
      `Summarize`. Verify: coverage of `internal/report` ≥ 80 %.

Exit criteria: `sh scripts/check.sh` passes, including the cross-OS vet and
build for linux, darwin and windows.

## Phase 1 — Migration sources

Each adapter: implement `migrate.Source`, register it, add a fixture project
`testdata/projects/<dialect>-<format>/` with `expected/` goldens, and extend
`TestGolden` coverage. Script line mapping must point at real file lines.

- [ ] **1.1 goose** (`-- +goose Up/Down`, `StatementBegin/End`,
      `NO TRANSACTION`; SQL files only; Go migrations reported via MIG009 as
      unparsed with the file path). Record the no-transaction flag on
      `Script` for SAF006.
- [ ] **1.2 dbmate** (`-- migrate:up` / `-- migrate:down`,
      `transaction:false`).
- [ ] **1.3 Flyway** (`V<ver>__<desc>.sql`, `U<ver>__` undo, `R__`
      repeatable — repeatables ordered after versioned, flagged on
      `Migration.Repeatable`; versions like `1.2.3` compared numerically per
      segment).
- [ ] **1.4 sqlfiles** — any directory of `.sql` files ordered by natural
      sort of the file name; no down scripts.
- [ ] **1.5 Prisma** (`prisma/migrations/<ts>_<name>/migration.sql`,
      `migration_lock.toml` provider → dialect when config says auto). Also
      parse `schema.prisma` models (`@@map`, `@map`, relations) into an ORM
      mapping file consumed later by `usage` (put the parser in
      `internal/orm/prisma`).
- [ ] **1.6 Drizzle** (`drizzle/*.sql` with `--> statement-breakpoint`
      separators, `meta/_journal.json` for order).
- [ ] **1.7 Code migrations: TypeORM, Knex, Sequelize** (TS/JS). Strategy,
      in order of preference:
      1. Static extraction: find `up`/`down` methods and collect SQL string
         literals passed to `queryRunner.query`, `knex.raw`,
         `queryInterface.sequelize.query`, including template literals
         without interpolation. Interpolated templates → MIG009 task.
      2. Builder calls (`knex.schema.createTable(...)`, `table.string(...)`,
         `queryInterface.addColumn(...)`, `createTable`): translate the
         common subset to `ddl.Op` directly (needs phase 2 types; until then
         emit them as `Unknown` statements with a synthesized description).
      Use a small hand-written JS/TS tokenizer (strings, template literals,
      comments, regex literals, brackets) in `internal/codescan`; do not
      embed a JS engine.
- [ ] **1.8 Code migrations: Alembic, Django** (Python). Same strategy:
      `op.execute("SQL")`, `migrations.RunSQL(...)` → SQL; `op.create_table`,
      `op.add_column(sa.Column(...))`, `op.drop_column`, `op.create_index`,
      `migrations.CreateModel/AddField/RemoveField/AlterField/RenameField`
      → ops. Ordering: Alembic `down_revision` graph (topological, report
      multiple heads as MIG012), Django `dependencies` graph per app.
- [ ] **1.9 Optional external SQL generation.** Config
      `migrations[].command` (e.g. `alembic upgrade head --sql`,
      `python manage.py sqlmigrate app 0001`) runs only when the user passes
      `--allow-commands`; its stdout is treated as the SQL of the migration.
      Document the security implication in README.
- [ ] **1.10 Auto-detection order** across all adapters with tests for
      ambiguous layouts (a directory matching two tools → usage error asking
      for an explicit `format`).

Exit criteria: every adapter has a golden fixture; `schemasweep analyze`
works on each fixture with `format: auto`.

## Phase 2 — DDL parser

`internal/ddl`: `Parse(stmt *sqlscan.Statement, d dialect.Dialect) []Op`. A
recursive-descent parser over significant tokens, one file per statement
family, dialect differences behind small switches. Unrecognized syntax inside
a recognized statement must degrade to a partial op plus a diagnostic, never
to a panic.

- [ ] **2.1 Op types** as listed in `docs/ARCHITECTURE.md`, each with
      `Stmt *sqlscan.Statement`. Identifier handling: quoted vs unquoted,
      schema qualification, dialect folding via `dialect.FoldIdent`.
- [ ] **2.2 CREATE TABLE**: columns (type with modifiers and arrays, NULL/NOT
      NULL, DEFAULT expression captured as text, identity/serial/
      AUTO_INCREMENT, GENERATED, COLLATE, inline PK/UNIQUE/CHECK/REFERENCES),
      table constraints, `IF NOT EXISTS`, `LIKE`, partitions (captured, not
      modeled), MySQL table options, SQLite `WITHOUT ROWID`/`STRICT`.
      Type normalization table per dialect (`int4`→`integer`,
      `character varying`→`varchar`, `bool`→`boolean`, MySQL display widths
      dropped, etc.) in `internal/ddl/types.go`.
- [ ] **2.3 ALTER TABLE**: every action of the three dialects that changes
      structure (add/drop/rename column, alter type/default/nullability,
      add/drop constraint, rename table, MySQL `MODIFY`/`CHANGE`/`ADD INDEX`,
      SQLite limited forms), multiple comma-separated actions.
- [ ] **2.4 Indexes**: CREATE [UNIQUE] INDEX [CONCURRENTLY] [IF NOT EXISTS],
      method, expressions, opclass, collation, DESC, INCLUDE, WHERE; DROP
      INDEX (MySQL `DROP INDEX x ON t`).
- [ ] **2.5 Other objects**: views (definition text kept), sequences, enum
      types and `ALTER TYPE ... ADD VALUE`, domains, functions/procedures and
      triggers (name + body text), `COMMENT ON`, `DROP ... [CASCADE]`,
      schemas, extensions (recorded, no structural effect), `RENAME TABLE`
      (MySQL).
- [ ] **2.6 Classification of non-DDL**: DML (for MIG008), transaction
      control, session settings, `DO` blocks, `CALL`, grants → explicit op
      kinds with no schema effect.
- [ ] **2.7 Corpus tests**: `testdata/ddl/<dialect>/*.sql` with
      `*.golden.json` op dumps; at least 300 statements per dialect including
      real-world dumps (pg_dump output, `mysqldump --no-data`, `sqlite3 .schema`).
      Fuzz `Parse` with the sqlscan fuzz corpus as seeds.
- [ ] **2.8 Wire MIG009** (unparsed statements) into the engine.

Exit criteria: ≥ 99 % of statements in the corpus classified (not
`Unknown`); fuzzing 5 min without failure.

## Phase 3 — Replay and history rules

- [ ] **3.1 `internal/replay`**: apply ops in migration order to
      `model.Schema`; track each object's history (`[]Change{Migration, Op}`)
      across renames; errors such as "drop of unknown column" become
      diagnostics attached to the migration, not failures.
- [ ] **3.2 Down replay**: function to apply a migration's down ops to a
      clone of the schema (implement `Schema.Clone`).
- [ ] **3.3 Schema diff** in `internal/model/diff.go` (shared by MIG007 and
      SCH009): object-level differences with stable ordering.
- [ ] **3.4 Rules** MIG002, MIG003, MIG004, MIG006, MIG007, MIG008.
- [ ] **3.5 MIG012** with a `git` history provider (`git log --format=...
      --name-status` via `os/exec`, optional, skipped when git is absent).
- [ ] **3.6 Squash**: MIG010 rule plus `schemasweep squash --before VERSION
      [--out DIR]` that renders the replayed schema as a baseline script in
      the source dialect (`internal/render`: deterministic DDL generation per
      dialect; tables in FK dependency order, then indexes, views, routines).
      Verification property: replaying the rendered baseline yields a schema
      equal (diff empty) to the replayed prefix — test it on every fixture.

Exit criteria: replay of every fixture succeeds; property test for squash
round-trip passes.

## Phase 4 — Safety rules

- [ ] **4.1** SAF001–SAF003, SAF005–SAF007 using replay to know whether a
      table pre-exists. **SAF004** lands in phase 7.
- [ ] **4.2** Per-format transaction semantics table
      (`internal/migrate/tx.go`) used by SAF006.

## Phase 5 — Schema rules

- [ ] **5.1** SCH001–SCH008 on the replayed schema, with fixtures per rule.
- [ ] **5.2** Fix rendering for SCH001/SCH003/SCH006/SCH007 through
      `internal/render` so fixes are valid SQL in the dialect.

## Phase 6 — Live inspection

- [ ] **6.1 `internal/inspect`** interface: `Inspect(ctx, dsn, opts)
      (*model.Schema, *model.Stats, error)`.
- [ ] **6.2 Postgres** via `github.com/jackc/pgx/v5` (pure Go): tables,
      columns (`format_type`), defaults (`pg_get_expr`), constraints, indexes
      (`pg_get_indexdef` parsed by the phase 2 parser), views, sequences and
      ownership, enums, routines, triggers; stats from `pg_stat_user_tables`,
      `pg_stat_user_indexes`, `pg_stats`, `pg_stat_database.stats_reset`,
      sizes. Support PG 13–18.
- [ ] **6.3 MySQL/MariaDB** via `github.com/go-sql-driver/mysql`:
      `information_schema` tables, `STATISTICS`, `KEY_COLUMN_USAGE`,
      `REFERENTIAL_CONSTRAINTS`; stats from `performance_schema`
      (`table_io_waits_summary_by_index_usage`) when enabled. MySQL 8.0/8.4,
      MariaDB 10.11/11.4.
- [ ] **6.4 SQLite** via `modernc.org/sqlite` (pure Go): `sqlite_schema`,
      `pragma_table_info`, `pragma_index_list/xinfo`,
      `pragma_foreign_key_list`; row counts only when `--sqlite-count`.
- [ ] **6.5 Safety**: read-only session settings, timeouts, DSN redaction
      (`internal/inspect/redact.go` with tests), `--database` flag that names
      the env var, never the DSN.
- [ ] **6.6 Rules** SCH009 and PRF001–PRF006; config thresholds
      (`rules.min_stats_days`, `min_rows`, `bloat_ratio`, `bloat_min_bytes`,
      `seq_scan_min_rows`) added to `config` with validation and docs.
- [ ] **6.7 Integration tests** (build tag `integration`): `docker compose -f
      docker-compose.test.yml up -d`; for every fixture project of a
      dialect: apply its up migrations to a fresh database (with the
      migrations' own SQL, via the driver), inspect, assert SCH009 finds zero
      drift. This cross-checks the parser, replay and inspector against the
      real engine. `make integration` runs them locally; when Docker is
      unavailable, install the engines natively and point the tests at them
      with `SCHEMASWEEP_TEST_PG_DSN`, `SCHEMASWEEP_TEST_MYSQL_DSN`,
      `SCHEMASWEEP_TEST_MARIADB_DSN` (tests skip with a clear message when a
      DSN is unset, and `make integration` fails if any was skipped).

Exit criteria: `make integration` passes against pg 13 and 18, MySQL 8.4,
MariaDB 11.4 and SQLite with no skipped tests.

## Phase 7 — Code usage

- [ ] **7.1 Walker** `internal/usage/walk.go`: parallel directory walk,
      honors `.gitignore` (implement the gitignore matching rules; tests from
      git's documentation examples), `code.exclude` globs, skips binaries
      (NUL byte in first 8 KiB) and files > 5 MiB, follows no symlinks.
- [ ] **7.2 Tokenizer and index**: scan each file once, extract identifier
      tokens (ASCII word chars), look them up in a hash set of all schema
      names and their variants (`snake_case`, `camelCase`, `PascalCase`,
      singular/plural for tables), record file/line. Comments and strings are
      not distinguished at this level; the SQL-in-strings extractor (7.4)
      is separate. Memory: store per-name counters plus the first N=20
      locations.
- [ ] **7.3 ORM mappings** (`internal/orm/*`): Prisma (from 1.5), TypeORM
      (`@Entity('name')`, `@Column({ name })`), Sequelize (`define`,
      `tableName`, `field`), Drizzle (`pgTable('name', { x: text('col') })`),
      SQLAlchemy (`__tablename__`, `Column('name')`, `mapped_column`),
      Django (`db_table`, `db_column`, default `<app>_<model>` naming), GORM
      struct tags (`gorm:"column:x"`, `TableName()`). A mapping turns a model
      attribute reference into a column reference.
- [ ] **7.4 SQL-in-strings extractor**: string literals in code that lex as
      SQL starting with SELECT/INSERT/UPDATE/DELETE/WITH; parse table and
      column references (FROM/JOIN/INTO/UPDATE targets, qualified names);
      detect `SELECT *` (ambiguity signal) and dynamic concatenation.
- [ ] **7.5 Rules** USE001–USE003 and SAF004 with the confidence model from
      `docs/RULES.md`.
- [ ] **7.6 Fixtures**: one multi-language fixture app per ORM with known
      used/unused columns; golden reports.

Exit criteria: fixtures' known-unused columns found, zero false positives on
known-used ones.

## Phase 8 — Decisions and fixes

- [ ] **8.1 `schemasweep decide --tasks F --decisions F [--out DIR]`**:
      validate with `aitask.Validate` plus SQL re-validation for
      `custom_sql` (must lex without diagnostics and parse to allowed op kinds
      per rule); exit 2 on invalid input with all errors listed.
- [ ] **8.2 `internal/fix`**: render accepted fixes and `drop`/`deprecate`/
      `custom_sql` decisions into migration files in the project's own format
      and naming scheme (next free version), one file per decision group,
      with down scripts. `reject`/`keep` → append to the suppression file
      `schemasweep.suppressions.yaml` (fingerprint, rule, rationale, date)
      which the engine honors.
- [ ] **8.3 `schemasweep explain RULEID`** prints the rule's section from an
      embedded copy of `docs/RULES.md` (`//go:embed`).
- [ ] **8.4 End-to-end test**: fixture → analyze → scripted decisions →
      decide → generated migration files replay cleanly and remove the
      findings on a second analyze.

## Phase 9 — Release

- [ ] **9.1 Real-world corpus**: `scripts/corpus.sh` shallow-clones a pinned
      list of open-source projects into `.corpus/` (git-ignored) — e.g.
      Mattermost (golang-migrate-style SQL), Cal.com (Prisma), Twenty
      (TypeORM), Zulip (Django), a pg_dump of a large schema — and runs
      analyze on each. `make corpus` asserts no crash and parse rate ≥ 99 %,
      and writes timings to `.corpus/summary.md`.
- [ ] **9.2 Benchmarks** (`make bench`) for the budgets in `docs/ARCHITECTURE.md` with a
      synthetic generator (`internal/testgen`): 10k migrations, 1M statements.
- [ ] **9.3 goreleaser**: archives for linux/darwin/windows × amd64/arm64,
      checksums, SBOM, Homebrew tap and Scoop manifest (disabled until the
      owner creates the tap repos), `go install` path documented.
- [ ] **9.4 Docs**: README quickstart for each supported tool, CI usage
      examples (GitHub Actions with SARIF upload, GitLab CI), screenshots of
      report.md, CONTRIBUTING.md, SECURITY.md.
- [ ] **9.5 Tag v0.1.0** after all exit criteria hold.
