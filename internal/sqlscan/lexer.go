// Package sqlscan is a tolerant, dialect-aware SQL lexer and statement
// splitter. It never fails: malformed input yields diagnostics and best-effort
// tokens, because migration histories routinely contain vendor syntax that no
// strict grammar accepts. It runs in a single linear pass and does not copy
// the source; token text is a slice of the input.
package sqlscan

import (
	"strings"

	"github.com/daminow/schemasweep/internal/dialect"
)

// utf8BOM is skipped at the start of input; editors on Windows add it.
const utf8BOM = "\xef\xbb\xbf"

// Kind classifies a token.
type Kind uint8

const (
	KindInvalid Kind = iota
	// KindWord is an unquoted identifier or keyword; the lexer does not
	// distinguish the two.
	KindWord
	KindQuotedIdent
	KindString
	KindNumber
	KindParam
	KindPunct
	// KindTerminator is the statement terminator: ";" or the delimiter set
	// with a MySQL DELIMITER command.
	KindTerminator
	KindComment
	// KindExecComment is a MySQL /*! ... */ or optimizer-hint /*+ ... */
	// comment, whose content the server may execute.
	KindExecComment
	KindSpace
)

var kindNames = [...]string{"invalid", "word", "quoted_ident", "string", "number", "param", "punct", "terminator", "comment", "exec_comment", "space"}

func (k Kind) String() string {
	if int(k) < len(kindNames) {
		return kindNames[k]
	}
	return "kind?"
}

// Significant reports whether the token carries meaning for parsing.
// Executable comments count: the server runs their content.
func (k Kind) Significant() bool {
	return k != KindSpace && k != KindComment
}

// Pos is a source position. Line and Col are 1-based; Col counts bytes.
type Pos struct {
	Offset int `json:"offset"`
	Line   int `json:"line"`
	Col    int `json:"col"`
}

// Token is a lexeme. Start and End are byte offsets into the source.
type Token struct {
	Kind         Kind
	Start, End   int
	Line, Col    int
	Unterminated bool
}

// Text returns the token's source text.
func (t Token) Text(src string) string { return src[t.Start:t.End] }

// Diagnostic reports a recoverable lexing problem.
type Diagnostic struct {
	Pos     Pos    `json:"pos"`
	Message string `json:"message"`
}

// Lexer produces tokens one at a time.
type Lexer struct {
	src       string
	d         dialect.Dialect
	pos       int
	line, col int
	delim     string
	diags     []Diagnostic
}

// NewLexer creates a lexer. A leading UTF-8 BOM is skipped.
func NewLexer(src string, d dialect.Dialect) *Lexer {
	l := &Lexer{src: src, d: d, line: 1, col: 1, delim: ";"}
	if strings.HasPrefix(src, utf8BOM) {
		l.pos = len(utf8BOM)
	}
	return l
}

// Diagnostics returns problems found so far.
func (l *Lexer) Diagnostics() []Diagnostic { return l.diags }

// Pos returns the current position.
func (l *Lexer) Pos() Pos { return Pos{Offset: l.pos, Line: l.line, Col: l.col} }

func (l *Lexer) diag(p Pos, msg string) {
	l.diags = append(l.diags, Diagnostic{Pos: p, Message: msg})
}

// advance moves n bytes forward, keeping line and column in sync.
func (l *Lexer) advance(n int) {
	end := l.pos + n
	if end > len(l.src) {
		end = len(l.src)
	}
	for ; l.pos < end; l.pos++ {
		if l.src[l.pos] == '\n' {
			l.line++
			l.col = 1
		} else {
			l.col++
		}
	}
}

// advanceTo moves to absolute offset off.
func (l *Lexer) advanceTo(off int) { l.advance(off - l.pos) }

func (l *Lexer) peek(i int) byte {
	if l.pos+i < len(l.src) {
		return l.src[l.pos+i]
	}
	return 0
}

// Next returns the next token; ok is false at end of input.
func (l *Lexer) Next() (tok Token, ok bool) {
	if l.pos >= len(l.src) {
		return Token{}, false
	}
	start := l.Pos()
	tok = Token{Start: l.pos, Line: start.Line, Col: start.Col}
	c := l.src[l.pos]

	switch {
	case l.delim != ";" && strings.HasPrefix(l.src[l.pos:], l.delim):
		l.advance(len(l.delim))
		tok.Kind = KindTerminator
	case isSpace(c):
		for l.pos < len(l.src) && isSpace(l.src[l.pos]) {
			l.advance(1)
		}
		tok.Kind = KindSpace
	case c == '-' && l.peek(1) == '-' && l.lineCommentAllowed():
		l.lineComment()
		tok.Kind = KindComment
	case c == '#' && l.d.HashComments():
		l.lineComment()
		tok.Kind = KindComment
	case c == '/' && l.peek(1) == '*':
		tok.Kind = KindComment
		if l.d == dialect.MySQL && (l.peek(2) == '!' || l.peek(2) == '+') {
			tok.Kind = KindExecComment
		}
		tok.Unterminated = !l.blockComment()
	case c == ';' && l.delim == ";":
		l.advance(1)
		tok.Kind = KindTerminator
	case c == '\'':
		tok.Kind = KindString
		tok.Unterminated = !l.quoted('\'', l.d.BackslashEscapes())
	case c == '"':
		if l.d.DoubleQuoteIsString() {
			tok.Kind = KindString
			tok.Unterminated = !l.quoted('"', true)
		} else {
			tok.Kind = KindQuotedIdent
			tok.Unterminated = !l.quoted('"', false)
		}
	case c == '`':
		tok.Kind = KindQuotedIdent
		tok.Unterminated = !l.quoted('`', false)
	case c == '[' && l.d == dialect.SQLite:
		tok.Kind = KindQuotedIdent
		if i := strings.IndexByte(l.src[l.pos+1:], ']'); i >= 0 {
			l.advance(i + 2)
		} else {
			l.advanceTo(len(l.src))
			tok.Unterminated = true
		}
	case (c == 'E' || c == 'e') && l.peek(1) == '\'' && l.d != dialect.MySQL:
		l.advance(1)
		tok.Kind = KindString
		tok.Unterminated = !l.quoted('\'', true)
	case c == '$' && l.d.DollarQuotes() && l.dollarQuote(&tok):
	case c == '$' && isDigit(l.peek(1)):
		l.advance(1)
		for l.pos < len(l.src) && isDigit(l.src[l.pos]) {
			l.advance(1)
		}
		tok.Kind = KindParam
	case c == '?':
		l.advance(1)
		tok.Kind = KindParam
	case c == ':' && isWordStart(l.peek(1)) && l.d != dialect.Postgres:
		l.advance(1)
		l.word()
		tok.Kind = KindParam
	case isDigit(c) || (c == '.' && isDigit(l.peek(1))):
		l.number()
		tok.Kind = KindNumber
	case isWordStart(c):
		l.word()
		tok.Kind = KindWord
	case c == ':' && l.peek(1) == ':':
		l.advance(2)
		tok.Kind = KindPunct
	default:
		l.advance(1)
		tok.Kind = KindPunct
	}

	tok.End = l.pos
	if tok.Unterminated {
		l.diag(start, "unterminated "+tok.Kind.String())
	}
	return tok, true
}

// lineCommentAllowed implements MySQL's rule that "--" starts a comment only
// when followed by whitespace, a control character or end of input.
func (l *Lexer) lineCommentAllowed() bool {
	if l.d != dialect.MySQL {
		return true
	}
	c := l.peek(2)
	return c == 0 || c <= ' '
}

func (l *Lexer) lineComment() {
	i := strings.IndexByte(l.src[l.pos:], '\n')
	if i < 0 {
		l.advanceTo(len(l.src))
		return
	}
	l.advance(i)
}

func (l *Lexer) blockComment() bool {
	nested := l.d.NestedBlockComments()
	depth := 0
	i := l.pos
	for i < len(l.src)-1 {
		switch {
		case l.src[i] == '/' && l.src[i+1] == '*':
			if depth == 0 || nested {
				depth++
			}
			i += 2
		case l.src[i] == '*' && l.src[i+1] == '/':
			depth--
			i += 2
			if depth == 0 {
				l.advanceTo(i)
				return true
			}
		default:
			i++
		}
	}
	l.advanceTo(len(l.src))
	return false
}

// quoted consumes a literal delimited by q. A doubled q is an escaped q;
// with backslash set, "\x" escapes any byte.
func (l *Lexer) quoted(q byte, backslash bool) bool {
	i := l.pos + 1
	for i < len(l.src) {
		switch c := l.src[i]; {
		case backslash && c == '\\':
			i += 2
		case c == q:
			if i+1 < len(l.src) && l.src[i+1] == q {
				i += 2
				continue
			}
			l.advanceTo(i + 1)
			return true
		default:
			i++
		}
	}
	l.advanceTo(len(l.src))
	return false
}

// dollarQuote consumes $tag$...$tag$ when the input at pos opens one. It
// leaves the lexer untouched and returns false otherwise, so "$1" and
// identifiers containing "$" fall through to other cases.
func (l *Lexer) dollarQuote(tok *Token) bool {
	rest := l.src[l.pos+1:]
	n := 0
	for n < len(rest) && rest[n] != '$' {
		if !isWordStart(rest[n]) && (n == 0 || !isDigit(rest[n])) {
			return false
		}
		n++
	}
	if n >= len(rest) {
		return false
	}
	tag := l.src[l.pos : l.pos+n+2]
	body := l.pos + len(tag)
	tok.Kind = KindString
	if i := strings.Index(l.src[body:], tag); i >= 0 {
		l.advanceTo(body + i + len(tag))
	} else {
		l.advanceTo(len(l.src))
		tok.Unterminated = true
	}
	return true
}

func (l *Lexer) number() {
	if l.src[l.pos] == '0' && (l.peek(1) == 'x' || l.peek(1) == 'X') {
		l.advance(2)
		for l.pos < len(l.src) && isHex(l.src[l.pos]) {
			l.advance(1)
		}
		return
	}
	for l.pos < len(l.src) {
		c := l.src[l.pos]
		switch {
		case isDigit(c) || c == '.' || c == '_':
			l.advance(1)
		case (c == 'e' || c == 'E') && (isDigit(l.peek(1)) || ((l.peek(1) == '+' || l.peek(1) == '-') && isDigit(l.peek(2)))):
			l.advance(2)
		default:
			return
		}
	}
}

// word stops at a custom delimiter so that "END$$" ends a statement when
// the delimiter is "$$", the way the mysql client splits input.
func (l *Lexer) word() {
	for l.pos < len(l.src) && isWordPart(l.src[l.pos]) {
		if l.delim != ";" && strings.HasPrefix(l.src[l.pos:], l.delim) {
			return
		}
		l.advance(1)
	}
}

// restOfLine consumes up to (not including) the next newline and returns
// it trimmed. Used for client-side commands such as DELIMITER.
func (l *Lexer) restOfLine() string {
	start := l.pos
	l.lineComment()
	return strings.TrimSpace(l.src[start:l.pos])
}

func isSpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f' || c == '\v'
}
func isDigit(c byte) bool { return c >= '0' && c <= '9' }
func isHex(c byte) bool {
	return isDigit(c) || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
}

// isWordStart accepts any non-ASCII byte so UTF-8 identifiers lex as words.
func isWordStart(c byte) bool {
	return c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c >= 0x80
}
func isWordPart(c byte) bool { return isWordStart(c) || isDigit(c) || c == '$' }
