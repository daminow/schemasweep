// Package aitask converts findings that need judgment into a task list an
// LLM (or a human) can answer, and validates the answers. The tool never
// calls a model itself: it writes ai-tasks.json, and later reads a
// decisions.json whose every action is checked against what the task allowed.
package aitask

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/daminow/schemasweep/internal/finding"
)

// SchemaVersion is bumped on any incompatible change to Task or Decision.
const SchemaVersion = "1"

// Action is what a decision may do. The set is closed on purpose: free-form
// output from a model is never executed.
type Action string

const (
	ActionAcceptFix  Action = "accept_fix"
	ActionReject     Action = "reject"
	ActionNeedsHuman Action = "needs_human"
	ActionDrop       Action = "drop"
	ActionKeep       Action = "keep"
	ActionDeprecate  Action = "deprecate"
	ActionCustomSQL  Action = "custom_sql"
)

// Snippet is source context around a finding location.
type Snippet struct {
	File      string `json:"file"`
	StartLine int    `json:"start_line"`
	Text      string `json:"text"`
}

// Task is one question for the model.
type Task struct {
	ID          string            `json:"id"`
	RuleID      string            `json:"rule_id"`
	Fingerprint string            `json:"fingerprint"`
	Question    string            `json:"question"`
	Facts       map[string]string `json:"facts,omitempty"`
	Snippets    []Snippet         `json:"snippets,omitempty"`
	Allowed     []Action          `json:"allowed_actions"`
	// ProposedFix is the deterministic fix the tool would apply if the
	// model answers accept_fix.
	ProposedFix *finding.Fix `json:"proposed_fix,omitempty"`
}

// File is the ai-tasks.json document.
type File struct {
	SchemaVersion string `json:"schema_version"`
	Instructions  string `json:"instructions"`
	Tasks         []Task `json:"tasks"`
}

// Decision is one answer in decisions.json.
type Decision struct {
	TaskID    string   `json:"task_id"`
	Action    Action   `json:"action"`
	Rationale string   `json:"rationale"`
	Up        []string `json:"up,omitempty"`
	Down      []string `json:"down,omitempty"`
}

// Instructions is embedded in every task file so the file is
// self-describing for whichever model receives it.
const Instructions = `Each task is a finding that deterministic analysis could not settle.
Answer every task with exactly one decision object in decisions.json:
{"task_id": "...", "action": <one of allowed_actions>, "rationale": "<one or two sentences citing facts or snippets>"}.
Use "needs_human" when the evidence is insufficient. Use "custom_sql" only when it is allowed,
and then also provide "up" and "down" statement lists; they are re-validated before use.
Do not invent facts that are not in the task.`

// actionsByRule overrides the default action set for rules whose decision
// is not just "apply the proposed fix or not".
var actionsByRule = map[string][]Action{
	"MIG005": {ActionKeep, ActionCustomSQL, ActionNeedsHuman},
	"USE001": {ActionDrop, ActionKeep, ActionDeprecate, ActionNeedsHuman},
	"USE002": {ActionDrop, ActionKeep, ActionDeprecate, ActionNeedsHuman},
	"PRF001": {ActionDrop, ActionKeep, ActionNeedsHuman},
	"MIG008": {ActionKeep, ActionCustomSQL, ActionNeedsHuman},
	"MIG009": {ActionKeep, ActionCustomSQL, ActionNeedsHuman},
}

var (
	defaultActions      = []Action{ActionAcceptFix, ActionReject, ActionNeedsHuman}
	defaultNoFixActions = []Action{ActionReject, ActionNeedsHuman}
)

// Build creates tasks for every finding that needs judgment. Snippets are
// read from root with contextLines lines around each location.
func Build(fs []finding.Finding, root string, contextLines int) File {
	out := File{SchemaVersion: SchemaVersion, Instructions: Instructions, Tasks: []Task{}}
	for i := range fs {
		f := &fs[i]
		if !f.NeedsJudgment() {
			continue
		}
		t := Task{
			ID:          "task-" + f.Fingerprint,
			RuleID:      f.RuleID,
			Fingerprint: f.Fingerprint,
			Question:    fmt.Sprintf("%s: %s. Is this a real problem, and what should be done?", f.Title, f.Message),
			Facts:       f.Evidence,
			Allowed:     defaultActions,
			ProposedFix: f.Fix,
		}
		if f.Fix == nil {
			t.Allowed = defaultNoFixActions
		}
		if a, ok := actionsByRule[f.RuleID]; ok {
			t.Allowed = a
		}
		for _, l := range f.Locations {
			if l.File == "" || l.Line == 0 {
				continue
			}
			if sn, err := readSnippet(root, l.File, l.Line, contextLines); err == nil {
				t.Snippets = append(t.Snippets, sn)
			}
		}
		out.Tasks = append(out.Tasks, t)
	}
	return out
}

// Validate checks decisions against the tasks they answer.
func Validate(tasks File, decisions []Decision) error {
	byID := make(map[string]*Task, len(tasks.Tasks))
	for i := range tasks.Tasks {
		byID[tasks.Tasks[i].ID] = &tasks.Tasks[i]
	}
	var errs []error
	seen := map[string]bool{}
	for _, d := range decisions {
		t, ok := byID[d.TaskID]
		switch {
		case !ok:
			errs = append(errs, fmt.Errorf("%s: unknown task", d.TaskID))
			continue
		case seen[d.TaskID]:
			errs = append(errs, fmt.Errorf("%s: answered twice", d.TaskID))
		case !allowed(t.Allowed, d.Action):
			errs = append(errs, fmt.Errorf("%s: action %q is not allowed (allowed: %v)", d.TaskID, d.Action, t.Allowed))
		case strings.TrimSpace(d.Rationale) == "":
			errs = append(errs, fmt.Errorf("%s: rationale is required", d.TaskID))
		case d.Action == ActionCustomSQL && len(d.Up) == 0:
			errs = append(errs, fmt.Errorf("%s: custom_sql requires up statements", d.TaskID))
		case d.Action != ActionCustomSQL && (len(d.Up) > 0 || len(d.Down) > 0):
			errs = append(errs, fmt.Errorf("%s: up/down are only accepted with custom_sql", d.TaskID))
		}
		seen[d.TaskID] = true
	}
	return errors.Join(errs...)
}

func allowed(list []Action, a Action) bool {
	for _, x := range list {
		if x == a {
			return true
		}
	}
	return false
}

// readSnippet returns lines [line-n, line+n] of root/rel. Reading is
// bounded so a huge single-line file cannot blow up the task file.
func readSnippet(root, rel string, line, n int) (Snippet, error) {
	f, err := os.Open(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		return Snippet{}, err
	}
	defer f.Close()
	const maxLine = 400
	start := max(1, line-n)
	end := line + n
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
	var b strings.Builder
	for i := 1; sc.Scan() && i <= end; i++ {
		if i < start {
			continue
		}
		text := sc.Text()
		if len(text) > maxLine {
			text = text[:maxLine] + "..."
		}
		b.WriteString(text)
		b.WriteByte('\n')
	}
	if err := sc.Err(); err != nil {
		return Snippet{}, err
	}
	return Snippet{File: rel, StartLine: start, Text: b.String()}, nil
}
