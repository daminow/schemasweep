package sqlscan

import (
	"strings"

	"github.com/daminow/schemasweep/internal/dialect"
)

// Statement is one SQL statement without its terminator.
type Statement struct {
	// Index is the 0-based ordinal of the statement in its source.
	Index int
	// Text spans from the first to the last significant token, comments
	// between them included.
	Text string
	// Tokens are the significant tokens only.
	Tokens []Token
	Start  Pos
	End    Pos
	src    string
}

// Source returns the full input the statement was cut from.
func (s *Statement) Source() string { return s.src }

// TokenText returns the text of the i-th significant token, or "".
func (s *Statement) TokenText(i int) string {
	if i < 0 || i >= len(s.Tokens) {
		return ""
	}
	return s.Tokens[i].Text(s.src)
}

// Word returns the i-th significant token upper-cased when it is a bare
// word, and "" otherwise. Parsers use it to match keywords.
func (s *Statement) Word(i int) string {
	if i < 0 || i >= len(s.Tokens) || s.Tokens[i].Kind != KindWord {
		return ""
	}
	return strings.ToUpper(s.Tokens[i].Text(s.src))
}

// HasPrefix reports whether the statement starts with the given keywords.
func (s *Statement) HasPrefix(words ...string) bool {
	for i, w := range words {
		if s.Word(i) != w {
			return false
		}
	}
	return true
}

// Split cuts src into statements. Empty statements are dropped. Handled
// constructs that contain inner semicolons:
//   - strings, quoted identifiers, comments and Postgres dollar quotes;
//   - MySQL DELIMITER commands (client-side, not returned as statements);
//   - BEGIN ... END bodies of triggers, procedures, functions and events
//     written without a custom delimiter (SQLite triggers, Postgres
//     BEGIN ATOMIC, MySQL via drivers that send whole files).
func Split(src string, d dialect.Dialect) ([]Statement, []Diagnostic) {
	l := NewLexer(src, d)
	var (
		out []Statement
		cur []Token
		blk blockTracker
	)
	flush := func() {
		if len(cur) > 0 {
			lastTok := cur[len(cur)-1]
			out = append(out, Statement{
				Index:  len(out),
				Text:   src[cur[0].Start:lastTok.End],
				Tokens: cur,
				Start:  Pos{Offset: cur[0].Start, Line: cur[0].Line, Col: cur[0].Col},
				End:    endPos(src, lastTok),
				src:    src,
			})
		}
		cur = nil
		blk = blockTracker{}
	}

	for {
		tok, ok := l.Next()
		if !ok {
			break
		}
		if !tok.Kind.Significant() {
			continue
		}
		if tok.Kind == KindTerminator {
			if l.delim == ";" {
				blk.terminatorInBody()
				if blk.depth > 0 {
					cur = append(cur, tok)
					continue
				}
			}
			flush()
			continue
		}
		if len(cur) == 0 && d == dialect.MySQL && tok.Kind == KindWord && strings.EqualFold(tok.Text(src), "DELIMITER") {
			p := Pos{Offset: tok.Start, Line: tok.Line, Col: tok.Col}
			if nd := l.restOfLine(); nd == "" {
				l.diag(p, "DELIMITER without a value")
			} else {
				l.delim = nd
			}
			continue
		}
		cur = append(cur, tok)
		if l.delim == ";" {
			blk.observe(src, cur)
		}
	}
	if blk.depth > 0 {
		l.diag(l.Pos(), "unterminated BEGIN ... END block")
	}
	flush()
	return out, l.Diagnostics()
}

// blockTracker counts BEGIN/CASE ... END nesting inside routine and trigger
// definitions so their inner semicolons do not end the statement. The
// control-flow closers END IF / END LOOP / END WHILE / END REPEAT are not
// counted, and neither are their openers, which keeps IF(...) function
// calls harmless.
type blockTracker struct {
	checked    bool
	routine    bool
	depth      int
	pendingEnd bool
}

func (b *blockTracker) observe(src string, cur []Token) {
	if !b.checked {
		if len(cur) < 2 {
			return
		}
		b.checked = true
		b.routine = isRoutineHeader(src, cur)
	}
	if !b.routine {
		return
	}
	tok := cur[len(cur)-1]
	w := ""
	if tok.Kind == KindWord {
		w = strings.ToUpper(tok.Text(src))
	}
	if b.pendingEnd {
		b.pendingEnd = false
		switch w {
		case "IF", "LOOP", "WHILE", "REPEAT":
			return
		case "CASE":
			b.close()
			return
		}
		b.close()
	}
	switch w {
	case "BEGIN", "CASE":
		b.depth++
	case "END":
		if b.depth > 0 {
			b.pendingEnd = true
		}
	}
}

// terminatorInBody resolves an END directly followed by the terminator.
func (b *blockTracker) terminatorInBody() {
	if b.pendingEnd {
		b.pendingEnd = false
		b.close()
	}
}

func (b *blockTracker) close() {
	if b.depth > 0 {
		b.depth--
	}
}

// isRoutineHeader looks at the words after CREATE, stopping at the first
// token that proves the statement is something else.
func isRoutineHeader(src string, cur []Token) bool {
	if !strings.EqualFold(cur[0].Text(src), "CREATE") {
		return false
	}
	for i := 1; i < len(cur) && i < 16; i++ {
		t := cur[i]
		if t.Kind == KindPunct && t.Text(src) == "(" {
			return false
		}
		if t.Kind != KindWord {
			continue
		}
		switch strings.ToUpper(t.Text(src)) {
		case "TRIGGER", "PROCEDURE", "FUNCTION", "EVENT":
			return true
		case "TABLE", "INDEX", "VIEW", "SEQUENCE", "TYPE", "SCHEMA", "DATABASE", "EXTENSION", "DOMAIN":
			return false
		}
	}
	return false
}

// endPos computes the position just after tok.
func endPos(src string, tok Token) Pos {
	line, col := tok.Line, tok.Col
	for i := tok.Start; i < tok.End; i++ {
		if src[i] == '\n' {
			line++
			col = 1
		} else {
			col++
		}
	}
	return Pos{Offset: tok.End, Line: line, Col: col}
}
