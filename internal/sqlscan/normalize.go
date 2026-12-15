package sqlscan

import "strings"

// Normalize renders a statement in a canonical form for equality checks:
// comments and layout are dropped, bare words are lower-cased, everything
// else (quoted identifiers, literals) is kept verbatim. Two statements with
// the same normalized form have the same effect regardless of formatting.
// The result is a comparison key, not SQL meant to be executed again.
func Normalize(s *Statement) string {
	var b strings.Builder
	b.Grow(len(s.Text))
	for i, t := range s.Tokens {
		text := t.Text(s.src)
		if i > 0 && needsSpace(s.Tokens[i-1], t) {
			b.WriteByte(' ')
		}
		if t.Kind == KindWord {
			b.WriteString(strings.ToLower(text))
		} else {
			b.WriteString(text)
		}
	}
	return b.String()
}

// needsSpace keeps a separator between tokens that would otherwise merge,
// and drops it around punctuation so "a ( b )" and "a(b)" normalize alike.
func needsSpace(prev, cur Token) bool {
	return prev.Kind != KindPunct && cur.Kind != KindPunct
}
