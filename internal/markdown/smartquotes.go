package markdown

import (
	"strings"
	"unicode"
)

// smartQuotes applies kramdown's default `smart_quotes` option to text
// content. Kramdown ships a SmartyPants port (RubyPants); the rule table and
// substitution map below are a faithful Go port of
// kramdown/parser/kramdown/smart_quotes.rb (SQ_RULES / SQ_SUBSTS), applied in
// order with first-match-wins per quote character. The oracle emits the
// actual Unicode characters (U+2018/2019/201C/201D), not entities.
//
// It runs on markdown TEXT only — never on code spans, raw HTML, or attribute
// values — matching kramdown, which applies it at parse time to text elements.

const (
	lsquo = '\u2018' // '
	rsquo = '\u2019' // '
	ldquo = '\u201C' // "
	rdquo = '\u201D' // "
)

// sqPunct is RubyPants' SQ_PUNCT character class (all ASCII).
const sqPunct = "!\"#$%'()*+,-./:;<=>?@[\\]^_`{|}~"

func smartQuotes(s string) string {
	r := []rune(s)
	n := len(r)
	var out []rune
	for i := 0; i < n; i++ {
		q := r[i]
		if q != '\'' && q != '"' {
			out = append(out, q)
			continue
		}
		// kramdown's SMART_QUOTES_RE ("[^\\]?[\"']") does not trigger on a
		// backslash-escaped quote.
		if i > 0 && r[i-1] == '\\' {
			out = append(out, q)
			continue
		}

		at := func(k int) rune { // rune k positions ahead of the quote, -1 past end
			j := i + k
			if j < 0 || j >= n {
				return -1
			}
			return r[j]
		}

		var rep rune
		skip := 0 // extra runes consumed (paired-quote rules)
		switch {
		case sqRule1(r, i):
			rep = opening(q)
		case sqRule2(at):
			rep = closing(q)
		case q == '"' && at(1) == '\'' && isWord(at(2)): // "' before a word
			out = append(out, ldquo, lsquo)
			skip = 1
			continue
		case q == '\'' && at(1) == '"' && isWord(at(2)): // '" before a word
			out = append(out, lsquo, ldquo)
			skip = 1
			continue
		case q == '\'' && isDigit(at(1)) && isDigit(at(2)) && at(3) == 's': // the '80s
			rep = rsquo
		case i > 0 && unicode.IsSpace(r[i-1]) && isWord(at(1)):
			rep = opening(q)
		case i > 0 && !sqCloseExcluded(r[i-1]):
			rep = closing(q)
		case at(1) == -1 || unicode.IsSpace(at(1)) || (at(1) == 's' && !isWord(at(2))): // possessive / end
			rep = closing(q)
		default:
			rep = opening(q)
		}
		out = append(out, rep)
		i += skip
	}
	return string(out)
}

// sqRule1: quote before one or two emphasis markers followed by a non-space.
func sqRule1(r []rune, i int) bool {
	j := i + 1
	cnt := 0
	for j < len(r) && (r[j] == '*' || r[j] == '_') && cnt < 2 {
		cnt++
		j++
	}
	return cnt >= 1 && j < len(r) && !unicode.IsSpace(r[j])
}

// sqRule2: quote before SQ_PUNCT (not "..") at a non-word-boundary.
func sqRule2(at func(int) rune) bool {
	p := at(1)
	if p == -1 || !strings.ContainsRune(sqPunct, p) {
		return false
	}
	if p == '.' && at(2) == '.' {
		return false
	}
	// \B after the punctuation: no boundary when the next rune is not a word char.
	return at(2) == -1 || !isWord(at(2))
}

func sqCloseExcluded(c rune) bool {
	switch c {
	case ' ', '\\', '\t', '\r', '\n', '[', '{', '(':
		return true
	}
	return false
}

// typographicSymbols applies kramdown's TYPOGRAPHIC_SYMS for the subset in
// use on this site: "..." → … (U+2026). Kramdown converts these at parse time
// in text content only — code spans, raw HTML and link destinations are not
// affected; applying it to rendered Text nodes matches that. The other rules
// (-- → ndash, --- → mdash, guillemets) do not occur in this site's body
// text (verified 2026-11-30); add them here if the site gains them.
func typographicSymbols(s string) string {
	return strings.ReplaceAll(s, "...", "\u2026")
}

func opening(q rune) rune {
	if q == '"' {
		return ldquo
	}
	return lsquo
}

func closing(q rune) rune {
	if q == '"' {
		return rdquo
	}
	return rsquo
}

// isWord matches Ruby's \w (ASCII word char).
func isWord(c rune) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_'
}

func isDigit(c rune) bool { return c >= '0' && c <= '9' }
