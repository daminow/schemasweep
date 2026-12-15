# Rule catalog

Every rule is deterministic: same input, same findings, byte for byte. A rule
never calls a network service, a database or an LLM. Live data (catalog,
statistics) is collected once by the inspector stage and passed in.

Each heading is `### <ID> — <Title>`; `internal/rules/rules_test.go` fails if
this file and the catalog in `internal/rules/catalog.go` disagree.

Fields used below:

- **Inputs** — what the rule needs (`migrations`, `schema` = schema replayed
  from migrations, `live_schema`, `stats`, `usage` = code reference index).
  The engine skips the rule and lists it under `skipped_rules` when an input
  is missing.
- **Confidence** — `high` means the evidence alone proves the problem and a
  fix may be proposed. `medium`/`low` findings become AI tasks.
- **Fix** — what `finding.fix` proposes. Fixes are text; schemasweep never
  executes SQL against a database.
- **Tests** — the minimum cases the implementation must cover.

Status of each rule is visible with `schemasweep rules`.

## Migrations

### MIG001 — Duplicate migration version

- Inputs: migrations. Dialects: all. Confidence: high. Severity: high.
- Detect: two or more migrations whose versions are equal after removing
  leading zeros (`0003_a` and `3_b`). Different formats in one project are
  compared per source.
- Fix: renumber all but one; no SQL.
- Tests: zero-padded collision; distinct versions; three-way collision.

### MIG002 — Inconsistent migration versioning

- Inputs: migrations. Confidence: high. Severity: info.
- Detect: mixed version styles in one source (sequential `0001` next to
  timestamps `20240101120000`), timestamps that are not valid dates, or a
  timestamp in the future relative to the newest git commit date (passed in,
  never `time.Now()`).
- Fix: none; informational.
- Tests: mixed styles; invalid month; all-consistent produces nothing.

### MIG003 — Object created and later dropped

- Inputs: migrations (replay). Confidence: high. Severity: low.
- Detect: a table, column, index, view, type or function created in
  migration A and dropped in a later migration B, with no use in between
  that must be preserved (e.g. data copied out of it). The pair is dead
  history.
- Fix: none directly; feeds MIG010 squash planning. Evidence lists A and B.
- Tests: create+drop table; add+drop column; create+drop+recreate (reported
  once for the first pair only); rename then drop (tracked through rename).

### MIG004 — Column churn across migrations

- Inputs: migrations (replay). Confidence: high. Severity: low.
- Detect: a single column altered three or more times (type, default,
  nullability, rename), or renamed back to a previous name.
- Fix: none; squash candidate evidence.
- Tests: three type changes; A→B→A rename; two changes produce nothing.

### MIG005 — Duplicate statement in migrations

- Inputs: migrations. Confidence: medium. Severity: medium.
- Detect: identical `sqlscan.Normalize` output for statements in up scripts
  of different (or the same) migrations, excluding transaction control,
  `SET`, `USE`, `PRAGMA` and MySQL executable comments.
- Fix: none; the AI decides whether the repeat is a mistake or a deliberate
  re-run after a revert.
- Tests: formatting-only differences match; quoted identifier case differs;
  BEGIN/COMMIT ignored.

### MIG006 — Missing down migration

- Inputs: migrations. Confidence: high. Severity: low.
- Detect: the format supports down migrations (golang-migrate, goose,
  dbmate, Flyway undo, Alembic, Knex/TypeORM/Sequelize) and a migration has
  none, or its down section is empty. Prisma and Django are exempt.
- Fix: when the up script consists only of statements with a mechanical
  inverse (CREATE TABLE/INDEX/VIEW, ADD COLUMN, ADD CONSTRAINT), propose the
  inverse as `fix.down`; otherwise no SQL.
- Tests: missing file; empty down; mechanical inverse generated; Prisma
  exempt.

### MIG007 — Down migration does not invert up

- Inputs: migrations (replay). Confidence: high. Severity: high.
- Detect: replay schema S, apply up then down, compare with S using the
  schema diff from SCH009. Any difference is a finding listing the objects.
- Fix: propose the missing inverse statements where mechanical.
- Tests: down forgets an index; down drops an extra column; perfect inverse
  produces nothing; unparsed statements make the rule skip that migration
  (and MIG009 reports them).

### MIG008 — Data change inside schema migration

- Inputs: migrations. Confidence: medium. Severity: medium.
- Detect: INSERT/UPDATE/DELETE/MERGE/COPY/TRUNCATE in an up script, or DO
  blocks and procedure calls whose bodies contain them.
- Fix: none; AI task asks whether it is seed data, a backfill that belongs
  in a separate job, or required for correctness.
- Tests: backfill UPDATE; seed INSERT; DDL-only migration produces nothing.

### MIG009 — Statement not understood by the DDL parser

- Inputs: migrations. Confidence: low. Severity: info.
- Detect: a statement the DDL parser classified as `Unknown`. These are
  excluded from replay, so downstream rules may be incomplete; the report
  states that.
- Fix: none; AI task with the statement text and allowed actions
  `keep` (no schema effect), `custom_sql` (describe the effect as DDL the
  parser understands) or `needs_human`.
- Tests: vendor-specific statement; DO block; parser gap is never a crash.

### MIG010 — History prefix can be squashed into a baseline

- Inputs: migrations (replay). Confidence: medium. Severity: info.
- Detect: the longest prefix of migrations, up to a cutoff that the config
  or CLI supplies (`--squash-before VERSION` or "older than N days"), whose
  replayed schema can be expressed as one baseline script. Evidence: how many
  migrations/statements/bytes the baseline replaces and how many MIG003/MIG004
  pairs disappear.
- Fix: `schemasweep squash` writes the baseline script plus tool-specific
  instructions (e.g. how to mark it applied in golang-migrate/Flyway/Prisma).
  Never deletes files itself.
- Tests: baseline replay equals prefix replay; DML in prefix blocks the
  squash (or is carried over verbatim and reported).

### MIG011 — Malformed SQL in migration

- Inputs: migrations. Confidence: high. Severity: high.
- Detect: lexer diagnostics: unterminated string, quoted identifier, block
  comment, dollar quote or BEGIN...END block; DELIMITER without a value.
- Fix: none.
- Tests: each diagnostic kind; correct file line for multi-section formats.

### MIG012 — Migration ordering conflict between branches

- Inputs: migrations. Confidence: medium. Severity: medium.
- Detect: two migrations touching the same object whose versions are within
  the configured window of each other but whose file creation order in git
  is reversed (requires the git history provider; skipped without git).
- Fix: none; AI task.
- Tests: synthetic git history fixture; no git produces a skip, not an error.

### MIG013 — Empty migration

- Inputs: migrations. Confidence: high. Severity: low.
- Detect: an up script with no statements (only comments or whitespace).
- Fix: description only (keep if already applied anywhere).
- Tests: comments-only file; BOM-only file; non-empty file produces nothing.

## Safety

These rules look at how a migration would behave on a populated production
database. "Existing table" means the table was created by an earlier
migration, not by the same one.

### SAF001 — Index built without CONCURRENTLY on existing table

- Inputs: migrations. Dialects: postgres. Confidence: high. Severity: medium.
- Detect: CREATE INDEX (or ADD UNIQUE/PRIMARY KEY creating an index) without
  CONCURRENTLY on an existing table.
- Fix: rewrite with `CREATE INDEX CONCURRENTLY` and a note that it must run
  outside a transaction.
- Tests: new table is exempt; CONCURRENTLY present is exempt.

### SAF002 — NOT NULL column added without default

- Inputs: migrations. Confidence: high. Severity: high.
- Detect: ADD COLUMN ... NOT NULL without DEFAULT on an existing table.
- Fix: add nullable column, backfill, then SET NOT NULL (three statements,
  `safe: true`).
- Tests: with default exempt; new table exempt; MySQL and SQLite variants.

### SAF003 — Column type change rewrites the table

- Inputs: migrations. Confidence: medium. Severity: medium.
- Detect: ALTER COLUMN TYPE / MODIFY COLUMN on an existing table, except
  changes known to be metadata-only for the dialect (e.g. Postgres varchar(n)
  to text or to a larger n).
- Fix: none; AI task when the size of the table is unknown.
- Tests: metadata-only widening exempt; int to bigint reported.

### SAF004 — Dropped or renamed object still referenced by code

- Inputs: migrations, usage. Confidence: medium. Severity: critical.
- Detect: DROP or RENAME of a table/column in the newest N migrations while
  the old name still has references in code.
- Fix: none; AI task with the referencing snippets.
- Tests: rename with stale references; drop with none produces nothing.

### SAF005 — Foreign key added without NOT VALID

- Inputs: migrations. Dialects: postgres. Confidence: high. Severity: medium.
- Detect: ADD CONSTRAINT ... FOREIGN KEY on an existing table without
  NOT VALID.
- Fix: `ADD CONSTRAINT ... NOT VALID` followed by `VALIDATE CONSTRAINT`.
- Tests: new table exempt; NOT VALID present exempt.

### SAF006 — CONCURRENTLY inside a transaction

- Inputs: migrations. Dialects: postgres. Confidence: high. Severity: high.
- Detect: CREATE/DROP INDEX CONCURRENTLY or REINDEX CONCURRENTLY in a script
  that the tool runs inside a transaction: explicit BEGIN in the file, or
  the format wraps migrations in transactions by default (golang-migrate
  does not; goose does unless `-- +goose NO TRANSACTION`; Flyway does).
- Fix: description of the tool-specific opt-out.
- Tests: explicit BEGIN; goose default and NO TRANSACTION annotation.

### SAF007 — Destructive statement

- Inputs: migrations. Confidence: high. Severity: info.
- Detect: DROP TABLE/COLUMN/SCHEMA/DATABASE, TRUNCATE, DELETE without WHERE.
- Fix: none; informational inventory for review.
- Tests: each statement kind; DROP INDEX is not destructive.

## Schema

Schema rules run on the replayed schema, and on the live schema when one is
available (locations then point at the database object).

### SCH001 — Duplicate index

- Inputs: schema. Confidence: high. Severity: medium.
- Detect: two indexes on the same table with identical keys (columns or
  expressions, order, direction, collation, opclass), method, predicate and
  INCLUDE list. Uniqueness counts: a unique and a non-unique index on the
  same keys → the non-unique one is the duplicate.
- Fix: `DROP INDEX` for the redundant one (never for constraint-backing
  indexes), `down` recreates it.
- Tests: identical; differ only by predicate (no finding); constraint-backed.

### SCH002 — Redundant prefix index

- Inputs: schema. Confidence: medium. Severity: low.
- Detect: a btree index whose keys are a leading prefix of another btree
  index on the same table with the same predicate, and which is not unique.
- Fix: DROP INDEX proposal; medium confidence because the shorter index can
  be deliberately smaller and hotter.
- Tests: (a) vs (a,b) reported; (b) vs (a,b) not; unique (a) vs (a,b) not.

### SCH003 — Foreign key without supporting index

- Inputs: schema. Confidence: high. Severity: medium.
- Detect: FK columns that are not a leading prefix of any index on the
  referencing table. MySQL creates these automatically; only report there if
  the index was explicitly dropped.
- Fix: CREATE INDEX (CONCURRENTLY on Postgres).
- Tests: composite FK with matching composite index; prefix match; MySQL.

### SCH004 — Table without primary key

- Inputs: schema. Confidence: high. Severity: medium.
- Detect: base table with no PRIMARY KEY. Report a unique NOT NULL
  candidate key as evidence when one exists.
- Fix: when a candidate key exists, `ADD PRIMARY KEY USING INDEX` (pg) or
  `ADD PRIMARY KEY` (others); otherwise none.
- Tests: with and without candidate key; SQLite rowid tables.

### SCH005 — Questionable column type

- Inputs: schema. Confidence: medium. Severity: low.
- Detect (per dialect): Postgres `timestamp` without time zone, `json`
  instead of `jsonb`, `serial` instead of identity, `money`, `varchar(n)` where
  text fits; all: floating point for monetary names (`price`, `amount`,
  `total`, `cost`, `balance`); MySQL `utf8`/`utf8mb3` charset, `float`
  for money; SQLite types outside the affinity names.
- Fix: description only; changes are data migrations.
- Tests: each smell; clean schema produces nothing.

### SCH006 — Orphan sequence or unused type

- Inputs: schema. Confidence: high (sequence) / medium (type). Severity: low.
- Detect: sequence not owned by a column and not referenced by any column
  default, view or routine; enum/domain type not used by any column,
  routine signature or other type.
- Fix: DROP SEQUENCE/TYPE with down.
- Tests: owned sequence exempt; sequence used via nextval default exempt.

### SCH007 — Duplicate constraint

- Inputs: schema. Confidence: high. Severity: low.
- Detect: two UNIQUE or CHECK constraints with identical columns/expression
  (normalized) on one table, or a UNIQUE constraint duplicating the primary
  key.
- Fix: DROP CONSTRAINT for the redundant one.
- Tests: unique equal to PK; two equal checks; different order of columns in
  UNIQUE is not a duplicate.

### SCH008 — Inconsistent naming

- Inputs: schema. Confidence: high. Severity: info.
- Detect: mixed conventions inside one schema measured by majority: table
  plural vs singular, snake_case vs camelCase columns, FK column naming
  (`user_id` vs `userId` vs `user`), index naming patterns.
- Fix: none.
- Tests: majority detection; ties produce nothing.

### SCH009 — Schema drift between migrations and database

- Inputs: schema, live_schema. Confidence: high. Severity: high.
- Detect: structural diff of the replayed and live schema: missing/extra
  tables, columns, indexes, constraints; type, nullability or default
  differences after per-dialect normalization. Objects excluded by config
  (`database.schemas`, ignore lists) are not compared.
- Fix: none automatically; the diff is the evidence. Each difference is a
  separate finding with object-level location.
- Tests: integration tests apply every fixture to a real database and assert
  zero drift; unit tests cover each diff kind.

## Performance (live statistics)

These rules require `stats`. When the statistics window (`stats.since`) is
shorter than `rules.min_stats_days` (default 14), confidence drops to `low`.

### PRF001 — Unused index

- Inputs: live_schema, stats. Confidence: medium. Severity: medium.
- Detect: index with zero scans in the window, not backing a constraint, not
  unique, on a table that received reads in the same window.
- Fix: DROP INDEX (CONCURRENTLY on pg) with down recreating it.
- Tests: constraint index exempt; short window lowers confidence.

### PRF002 — Column is always NULL

- Inputs: live_schema, stats. Confidence: medium. Severity: low.
- Detect: null fraction = 1 on a table with at least `rules.min_rows`
  (default 1000) rows.
- Fix: none; AI task combined with USE001 evidence when available.
- Tests: small table exempt; null fraction 0.99 not reported.

### PRF003 — Column holds a single value

- Inputs: live_schema, stats. Confidence: low. Severity: info.
- Detect: distinct count = 1 and null fraction = 0 on a table with at least
  `rules.min_rows` rows; booleans and enum-like columns included.
- Fix: none.
- Tests: threshold; boolean always true.

### PRF004 — Table is empty and never written

- Inputs: live_schema, stats. Confidence: medium. Severity: low.
- Detect: row estimate 0 and no inserts/updates/deletes in the window.
- Fix: none; AI task combined with USE002.
- Tests: short window; table with deletes is not reported.

### PRF005 — Table or index bloat

- Inputs: live_schema, stats. Dialects: postgres. Confidence: low. Severity: low.
- Detect: estimated bloat ratio above `rules.bloat_ratio` (default 0.5) and
  size above `rules.bloat_min_bytes` (default 100 MiB), using the standard
  catalog-based estimate (no pgstattuple requirement).
- Fix: description of VACUUM FULL / pg_repack / REINDEX CONCURRENTLY.
- Tests: estimator unit tests against known catalog snapshots.

### PRF006 — Large table read by sequential scans

- Inputs: live_schema, stats. Confidence: low. Severity: medium.
- Detect: table above `rules.seq_scan_min_rows` rows where sequential scans
  exceed index scans in the window.
- Fix: none; AI task (needs query knowledge).
- Tests: thresholds.

## Usage (code references)

The usage index maps every table and column name (and its naming variants:
snake_case, camelCase, PascalCase, singular/plural for tables, ORM mapping
names from Prisma schema, TypeORM/Sequelize/Drizzle/SQLAlchemy/Django model
definitions) to reference locations in source files. Views, routines and
triggers in the schema also count as references.

Confidence rules for USE001/USE002:

- `high`: zero references anywhere and no ambiguity signals.
- `medium`: zero direct references but ambiguity exists (`SELECT *` on the
  table, dynamic SQL string building, generic repositories, the name is a
  common English word that appears in unrelated code).
- `low`: references only in tests, migrations or generated code.

### USE001 — Column not referenced by code

- Inputs: schema, usage. Confidence: per the rules above. Severity: medium.
- Detect: a column with no references outside migrations, except primary key
  columns and columns created by the ORM implicitly (`created_at`,
  `updated_at` when the ORM manages them).
- Fix: DROP COLUMN with down re-adding it (data is not restored; `safe: false`).
- Tests: camelCase reference; reference only in a view; SELECT * lowers
  confidence; generated code ignored.

### USE002 — Table not referenced by code

- Inputs: schema, usage. Confidence: per the rules above. Severity: medium.
- Detect: a table with no references outside migrations and no incoming FKs
  from referenced tables.
- Fix: DROP TABLE proposal, `safe: false`.
- Tests: join table referenced only via ORM relation config; plural/singular.

### USE003 — Code references a missing table or column

- Inputs: schema, usage. Confidence: low. Severity: high.
- Detect: an identifier inside SQL string literals in code (detected by the
  SQL-in-strings extractor, not by plain word matching) that names a table
  or `table.column` absent from the schema.
- Fix: none; AI task.
- Tests: typo in raw SQL; CTE names and aliases are not reported.
