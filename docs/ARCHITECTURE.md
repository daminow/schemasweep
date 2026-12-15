# Architecture

schemasweep analyzes a project's database layer — migration history, the
schema it produces, the live database and the application code that uses
it — and reports problems with evidence and proposed fixes. Analysis is
deterministic. Questions that need judgment are exported as a task file for
an LLM or a human; their answers come back as a constrained decision file
that the tool validates before turning it into fixes.

## Principles

1. **Deterministic first.** Rules are pure functions of their inputs. Same
   inputs give byte-identical reports on every OS. No `time.Now()`, map
   iteration order or absolute paths leak into output.
2. **AI only decides, never executes.** The tool does not call any model.
   `ai-tasks.json` carries facts, snippets and a closed set of allowed
   actions; `decisions.json` is validated against it (`internal/aitask`).
3. **Never write to a database.** Inspectors open read-only transactions with
   a statement timeout. Fixes are files for humans to review and apply.
4. **Tolerant parsing.** Real migration histories contain vendor syntax.
   Nothing may panic or abort the run: unknown input becomes a diagnostic or
   an `Unknown` statement that is reported (MIG009) and excluded from replay.
5. **Pure Go, no cgo.** One static binary per OS/arch.
6. **Scales linearly.** Single-pass lexing, bounded parallelism, streaming
   file walks, no whole-repo buffering.

## Pipeline

```
           ┌──────────────┐   ┌────────────┐   ┌──────────┐
config ──▶ │ migrate      │──▶│ ddl parser │──▶│ replay   │──▶ replayed schema ─┐
           │ (sources)    │   │ (typed ops)│   │ (lineage)│                     │
           └──────────────┘   └────────────┘   └──────────┘                     ▼
           ┌──────────────┐                                              ┌────────────┐
DSN env ─▶ │ inspect      │──────────────── live schema + stats ────────▶│ rules      │──▶ findings
           └──────────────┘                                              │ (pure)     │
           ┌──────────────┐                                              └────────────┘
code ────▶ │ usage        │──────────────── reference index ────────────────────▲
           └──────────────┘
findings ─▶ report (json, markdown, sarif) + aitask (ai-tasks.json)
decisions.json ─▶ aitask.Validate ─▶ fix writer (migration files in the project's format)
```

`internal/engine` is the only package that knows the stage order. Stages
produce values in `rules.Context`; a missing input makes dependent rules skip
with a reason instead of failing.

## Packages

| Package | Responsibility | Must not |
|---|---|---|
| `internal/dialect` | engine identity, identifier folding, lexical switches | import anything internal |
| `internal/sqlscan` | lexer, statement splitter, normalization | allocate per byte, panic, know about DDL |
| `internal/ddl` *(planned)* | classify statements and parse DDL into typed ops per dialect | touch the filesystem |
| `internal/migrate` | discover migrations per tool, order them, parse scripts in parallel | interpret SQL beyond splitting |
| `internal/replay` *(planned)* | apply ops to `model.Schema`, keep per-object history | read files |
| `internal/model` | dialect-neutral schema and statistics types | contain logic beyond lookups |
| `internal/inspect` *(planned)* | read live catalogs and statistics (pg, mysql, sqlite) | issue any write, DDL or long query |
| `internal/usage` *(planned)* | walk code, build identifier → locations index, ORM mappings | execute project code |
| `internal/rules` | catalog and checks | do I/O |
| `internal/finding` | finding type, severity, confidence, fingerprint | depend on rules |
| `internal/aitask` | build AI tasks, validate decisions | call a model |
| `internal/report` | JSON/Markdown/SARIF writers | change findings |
| `internal/fix` *(planned)* | render decisions and high-confidence fixes as migration files | apply them |
| `internal/engine` | orchestrate stages | contain rule logic |
| `internal/cli` | flags, exit codes, file outputs | contain analysis logic |

## Key data types

- `sqlscan.Statement` — text, significant tokens, start/end positions; the
  source string is shared, never copied.
- `migrate.Migration` — version, name, format, `Up`/`Down` scripts.
  `Script.Line` maps statement lines to file lines for multi-section files.
- `ddl.Op` *(planned)* — one schema change: `CreateTable`, `DropTable`,
  `RenameTable`, `AddColumn`, `DropColumn`, `RenameColumn`, `AlterColumn`
  (type/default/nullability), `CreateIndex`, `DropIndex`, `AddConstraint`,
  `DropConstraint`, `CreateView`, `DropView`, `CreateSequence`, `CreateType`,
  `CreateRoutine`, `CreateTrigger`, `Comment`, `Unknown`; every op carries
  its source statement for locations.
- `model.Schema` — tables, columns, indexes, constraints, views, sequences,
  enums, routines, triggers; every object has an `Origin`.
- `finding.Finding` — rule, severity, confidence, locations, evidence, fix,
  fingerprint (stable across line moves).

## Contracts

### Exit codes

| Code | Meaning |
|---|---|
| 0 | success, no finding at or above `fail_on` |
| 1 | success, findings at or above `fail_on` |
| 2 | usage or configuration error |
| 3 | runtime error (I/O, database, internal) |

### Report

`report.json` with `schema_version`. Findings sorted by severity desc, rule,
file, line. Paths are slash-separated and relative to the project root.
`docs/report.schema.json` is the JSON Schema; a test validates the golden
reports against it.

### Determinism checklist for every change

- iterate maps through sorted keys;
- relative, slash-separated paths in output;
- no wall-clock time except `generated_at`, which tests leave empty;
- parallel stages write into pre-sized slots or sort their output.

## Live database safety

- DSN only from the environment variable named in config (`DATABASE_URL`
  by default). Never logged; errors pass through a redactor that strips
  credentials from URLs and `password=` pairs.
- Postgres: `SET SESSION CHARACTERISTICS AS TRANSACTION READ ONLY`,
  `statement_timeout`, `lock_timeout = 1s`, `application_name =
  'schemasweep'`; only catalog and `pg_stat_*` views. MySQL:
  `SET SESSION TRANSACTION READ ONLY`, `MAX_EXECUTION_TIME`;
  `information_schema` and `performance_schema` only. SQLite: open with
  `mode=ro` and `_pragma=query_only(1)`.
- Never run `ANALYZE`, `VACUUM`, `pgstattuple` or anything that takes locks.

## Performance budgets

Measured with `make bench` on a 4-core machine; record the numbers in the
commit body of any change that affects them:

| Workload | Budget |
|---|---|
| `sqlscan.Split` throughput | ≥ 150 MB/s, ≤ 1 allocation per 8 tokens |
| 10,000 migrations / 1,000,000 statements, static analysis | < 10 s, < 1.5 GB RSS |
| usage scan of 100,000 files / 2 GB | < 30 s |

## Extending

- New migration tool: implement `migrate.Source`, register in `init`, add a
  fixture project under `testdata/projects/`, regenerate goldens.
- New rule: add metadata in `catalog.go`, the check in a file named after its
  category, a `### ID — Title` section in `docs/RULES.md`, unit tests, and a
  fixture that triggers it.
- New dialect: extend `dialect`, `sqlscan` switches, the `ddl` parser, an
  inspector and the integration compose file.
