# schemasweep

Deterministic analyzer for long-lived databases: migration histories,
schemas, live databases and the code that uses them. It finds duplicate and
dead migrations, unsafe operations, redundant indexes, unused columns and
tables, drift between migrations and production, and proposes fixes —
without an LLM. Only genuinely ambiguous findings are exported as a small,
structured task list for a model or a human to decide.

> Status: early development. See [docs/PLAN.md](docs/PLAN.md) for what is
> implemented and what is next; `schemasweep rules` lists every rule with its
> status.

## Why

Projects that live for years accumulate hundreds of migrations: tables
created and dropped again, indexes added twice, columns nobody reads,
down scripts that do not undo their up scripts. Reviewing that by hand is
slow, and feeding it all to an LLM is expensive and unreliable. schemasweep
does the mechanical part exactly and cheaply, and narrows the judgment calls
to a list of precise questions with evidence attached.

## Supported

| | Postgres | MySQL / MariaDB | SQLite |
|---|---|---|---|
| Migration analysis | yes | yes | yes |
| Live inspection | planned | planned | planned |

Migration tools: golang-migrate today; goose, dbmate, Flyway, plain SQL
directories, Prisma, Drizzle, TypeORM, Knex, Sequelize, Alembic and Django
are planned (phase 1).

## Install

```sh
go install github.com/daminow/schemasweep/cmd/schemasweep@latest
```

Single static binary, no cgo; builds for Linux, macOS and Windows on amd64
and arm64.

## Use

```sh
schemasweep analyze --migrations db/migrations --dialect postgres
```

Writes `.schemasweep/report.json`, `report.md` and `ai-tasks.json`. Exit code
is 1 when a finding reaches `--fail-on` (default `high`), so it works as a CI
gate. Other commands:

```sh
schemasweep rules            # rule catalog with status
schemasweep split file.sql   # how the splitter sees a file (debugging)
schemasweep version
```

### Configuration

`schemasweep.yaml` in the project root (all keys optional):

```yaml
version: 1
dialect: postgres            # postgres | mysql | sqlite
migrations:
  - path: db/migrations
    format: auto             # or golang-migrate, goose, prisma, ...
database:
  dsn_env: DATABASE_URL      # name of the env var; never put the DSN here
  schemas: [public]
code:
  paths: ["."]
  exclude: ["vendor/**", "node_modules/**"]
rules:
  disable: [SCH008]
  severity: {MIG006: info}
report:
  out_dir: .schemasweep
  formats: [json, markdown, ai-tasks]
  fail_on: high              # or never
```

### Working with an LLM

`ai-tasks.json` contains only findings with medium or low confidence, each
with facts, code snippets and the closed set of actions allowed for it. Give
the file to a model and ask for `decisions.json`; schemasweep validates the
answers before using them. Details: [docs/AI_PROTOCOL.md](docs/AI_PROTOCOL.md).

## Safety

- Never writes to a database. Live inspection (planned) uses read-only
  sessions with statement and lock timeouts.
- Never executes project code unless `--allow-commands` is passed for
  migration tools that must generate SQL themselves.
- Connection strings are read from an environment variable and redacted from
  all output.

## Development

See [AGENTS.md](AGENTS.md) for commands, conventions and the definition of
done, [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) for the design and
[docs/RULES.md](docs/RULES.md) for the rule specifications.

## License

MIT
