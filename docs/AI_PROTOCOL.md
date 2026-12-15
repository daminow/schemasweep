# AI task protocol

schemasweep never calls a language model. It produces a task file for the
findings that deterministic analysis cannot settle and accepts a decision
file back. This keeps model usage small (only ambiguous cases), auditable
(every answer cites given facts) and safe (answers select from a closed set
of actions; nothing a model writes is executed unvalidated).

## Flow

```
schemasweep analyze            → .schemasweep/report.json, ai-tasks.json
<model or human answers tasks> → decisions.json
schemasweep decide             → validates decisions, writes fixes/ (planned)
```

## Which findings become tasks

Every finding whose `confidence` is not `high`. High-confidence findings are
mechanical: their `fix` can be applied after normal code review.

## ai-tasks.json

```json
{
  "schema_version": "1",
  "instructions": "…how to answer…",
  "tasks": [
    {
      "id": "task-bf7e084f82de6ebe",
      "rule_id": "MIG005",
      "fingerprint": "bf7e084f82de6ebe",
      "question": "Duplicate statement in migrations: … Is this a real problem, and what should be done?",
      "facts": {"normalized": "create index users_email_idx on users(email)"},
      "snippets": [{"file": "db/migrations/0003_reindex_email.up.sql", "start_line": 1, "text": "…"}],
      "allowed_actions": ["keep", "custom_sql", "needs_human"],
      "proposed_fix": null
    }
  ]
}
```

Task ids are derived from finding fingerprints, so they stay the same across
runs while the finding exists. A decisions file can therefore be kept in the
repository and re-validated on every run.

## decisions.json

An array of objects:

| Field | Required | Notes |
|---|---|---|
| `task_id` | yes | must exist in the current task file |
| `action` | yes | one of the task's `allowed_actions` |
| `rationale` | yes | one or two sentences citing facts or snippets |
| `up`, `down` | only with `custom_sql` | statement lists; re-lexed and parsed, rejected if malformed or containing statements outside the allowed kinds for the rule |

Validation (`aitask.Validate`) rejects unknown tasks, duplicate answers,
disallowed actions, missing rationale, and SQL outside `custom_sql`.

## Actions

| Action | Meaning | Result |
|---|---|---|
| `accept_fix` | the proposed fix is right | fix files written |
| `reject` | false positive | fingerprint added to the suppression baseline with the rationale |
| `needs_human` | evidence insufficient | listed in the decide summary, nothing written |
| `drop` | remove the object | DROP migration with down written |
| `keep` | object is used / statement is intended | suppression with rationale |
| `deprecate` | keep now, plan removal | comment-on-object migration and a report entry |
| `custom_sql` | model supplies the change | validated SQL written as a migration |

## Prompting a model

Give the model `ai-tasks.json` verbatim and ask for `decisions.json` only.
The `instructions` field inside the file is the complete instruction set; no
other context is needed. Batch large task files by `rule_id`.
