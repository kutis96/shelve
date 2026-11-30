// Package yamlite parses the closed YAML subset used by
// oneday.comesfrom.space's _config.yml and document front matter. The full
// inventory (verified 2026-11-30, see docs/jelly-surface.md §YAML) is:
//
//   - key: plain-scalar            (strings, one int)
//   - key: "quoted" / 'quoted'     (+ optional inline comment)
//   - key: followed by an indented list of scalars (- item)
//   - key: >- folded block scalar  (the site description; | and chomping
//     supported for completeness)
//   - full-line comments, blank lines
//
// It is deliberately NOT a general-purpose YAML parser: no anchors/aliases,
// no flow syntax ({}, []), no nested mappings. A construct outside the
// subset produces an explicit error naming the line (AGENTS.md rule 7), so
// a site that grows gets a loud failure instead of a silent misparse — the
// same closed-subset discipline as the Liquid engine. Value types: string,
// int, bool, nil, or []any of scalars.
package yamlite

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Error reports a parse failure at a specific input line.
type Error struct {
	Line int
	Msg  string
}

func (e *Error) Error() string { return fmt.Sprintf("line %d: %s", e.Line, e.Msg) }

// Parse parses data into the top-level mapping of a YAML document.
func Parse(data []byte) (map[string]any, error) {
	p := &parser{}
	if err := p.init(string(data)); err != nil {
		return nil, err
	}
	return p.parseMapping()
}

type line struct {
	num    int // 1-based input line number
	indent int // leading spaces (tabs are rejected in init)
	text   string
}

type parser struct {
	lines []line
	i     int
}

func (p *parser) errf(ln line, format string, a ...any) error {
	return &Error{Line: ln.num, Msg: fmt.Sprintf(format, a...)}
}

// init splits into lines and rejects tabs in indentation (YAML forbids them).
func (p *parser) init(s string) error {
	for i, raw := range strings.Split(s, "\n") {
		if len(raw) > 0 && raw[len(raw)-1] == '\r' {
			raw = raw[:len(raw)-1]
		}
		indent := 0
		for indent < len(raw) && raw[indent] == ' ' {
			indent++
		}
		if indent < len(raw) && raw[indent] == '\t' {
			return &Error{Line: i + 1, Msg: "tab in indentation (YAML forbids tabs)"}
		}
		p.lines = append(p.lines, line{num: i + 1, indent: indent, text: raw[indent:]})
	}
	return nil
}

// skipInsignificant advances past blank lines and full-line comments.
func (p *parser) skipInsignificant() {
	for p.i < len(p.lines) {
		t := strings.TrimSpace(p.lines[p.i].text)
		if t == "" || strings.HasPrefix(t, "#") {
			p.i++
			continue
		}
		return
	}
}

func (p *parser) parseMapping() (map[string]any, error) {
	out := map[string]any{}
	base := -1
	for {
		p.skipInsignificant()
		if p.i >= len(p.lines) {
			break
		}
		ln := p.lines[p.i]
		if base == -1 {
			base = ln.indent
		}
		if ln.indent > base {
			return nil, p.errf(ln, "unexpected indentation — nested mappings are outside the closed YAML subset")
		}
		if ln.indent < base {
			break // dedent: this mapping is done (defensive; top level never sees it)
		}
		key, rest, ok := splitKey(ln.text)
		if !ok {
			return nil, p.errf(ln, "expected 'key: value' or 'key:', got %q", ln.text)
		}
		p.i++
		val, err := p.parseValue(base, strings.TrimSpace(rest), ln)
		if err != nil {
			return nil, err
		}
		out[key] = val
	}
	return out, nil
}

func (p *parser) parseValue(keyIndent int, rest string, keyLine line) (any, error) {
	if rest == "" {
		// Bare key: a more-indented list of scalars follows, or the value is null.
		p.skipInsignificant()
		if p.i >= len(p.lines) || p.lines[p.i].indent <= keyIndent {
			return nil, nil
		}
		nxt := p.lines[p.i]
		if nxt.text == "-" || strings.HasPrefix(nxt.text, "- ") {
			return p.parseList(nxt.indent)
		}
		return nil, p.errf(nxt, "nested mappings are outside the closed YAML subset (value of %q)", keyLine.text)
	}

	valuePart, err := splitInlineComment(rest)
	if err != nil {
		return nil, p.errf(keyLine, "%v", err)
	}
	if blockHeaderRE.MatchString(valuePart) {
		return p.blockScalar(keyIndent, valuePart)
	}
	return scalarFrom(valuePart)
}

func (p *parser) parseList(base int) ([]any, error) {
	var items []any
	for {
		p.skipInsignificant()
		if p.i >= len(p.lines) {
			break
		}
		ln := p.lines[p.i]
		if ln.indent < base {
			break // dedent: list over; the line belongs to the outer mapping
		}
		if ln.indent > base {
			return nil, p.errf(ln, "nested lists are outside the closed YAML subset")
		}
		var itemText string
		switch {
		case ln.text == "-":
			itemText = ""
		case strings.HasPrefix(ln.text, "- "):
			itemText = ln.text[2:]
		default:
			break // not an item — outer mapping's line; stop here
		}
		p.i++
		if itemText == "" {
			items = append(items, nil)
			continue
		}
		vp, err := splitInlineComment(itemText)
		if err != nil {
			return nil, p.errf(ln, "%v", err)
		}
		val, err := scalarFrom(vp)
		if err != nil {
			return nil, p.errf(ln, "%v", err)
		}
		items = append(items, val)
	}
	return items, nil
}

// blockScalar handles | and > with optional chomping (-/+) and explicit
// indent digit. Content: the following lines indented deeper than the key.
func (p *parser) blockScalar(keyIndent int, header string) (string, error) {
	style := header[0] // '|' or '>'
	chomp := byte(0)   // 0 = clip
	explicit := 0
	for _, c := range header[1:] {
		switch {
		case c == '-' || c == '+':
			chomp = byte(c)
		case c >= '1' && c <= '9':
			explicit = int(c - '0')
		default:
			return "", fmt.Errorf("unsupported block scalar header %q", header)
		}
	}

	var raw []string
	contentIndent := keyIndent + explicit
	for p.i < len(p.lines) {
		ln := p.lines[p.i]
		if ln.text == "" {
			raw = append(raw, "") // tentative; trailing blanks trimmed below
			p.i++
			continue
		}
		if ln.indent <= keyIndent {
			break
		}
		if contentIndent == keyIndent+explicit && explicit == 0 {
			contentIndent = ln.indent // first content line sets the indent
		}
		if ln.indent < contentIndent {
			break
		}
		raw = append(raw, strings.TrimPrefix(ln.text, strings.Repeat(" ", ln.indent-contentIndent)))
		p.i++
	}
	for len(raw) > 0 && raw[len(raw)-1] == "" {
		raw = raw[:len(raw)-1] // trailing blanks are not content here
	}

	var s string
	if style == '|' {
		s = strings.Join(raw, "\n")
	} else { // folded: single newlines become spaces, blank lines stay newlines
		var b strings.Builder
		prevBlank := true
		for _, l := range raw {
			if l == "" {
				b.WriteString("\n")
				prevBlank = true
				continue
			}
			if !prevBlank && b.Len() > 0 {
				b.WriteByte(' ')
			}
			b.WriteString(l)
			prevBlank = false
		}
		s = b.String()
	}

	switch chomp {
	case '-': // strip: no trailing newline
		s = strings.TrimRight(s, "\n")
	case '+': // keep: as collected
	default: // clip: exactly one trailing newline when non-empty
		if s != "" {
			s = strings.TrimRight(s, "\n") + "\n"
		}
	}
	return s, nil
}

// ---------------------------------------------------------------------------
// Scalars and comments
// ---------------------------------------------------------------------------

var blockHeaderRE = regexp.MustCompile(`^[|>][+-]?\d*$`)

func splitKey(s string) (key, rest string, ok bool) {
	if i := strings.Index(s, ": "); i > 0 {
		k := s[:i]
		if validKey(k) {
			return k, s[i+2:], true
		}
	}
	if strings.HasSuffix(s, ":") && len(s) > 1 {
		k := s[:len(s)-1]
		if validKey(k) {
			return k, "", true
		}
	}
	return "", "", false
}

func validKey(k string) bool {
	for i, c := range k {
		switch {
		case c == '_' || c == '-':
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z':
		case i > 0 && c >= '0' && c <= '9':
		default:
			return false
		}
	}
	return k != ""
}

// splitInlineComment returns the value part of an inline value, dropping a
// trailing comment. A '#' starts a comment only at line start or after
// whitespace (YAML rule), and never inside quotes. For quoted values the
// remainder after the closing quote must be blank/comment only.
func splitInlineComment(s string) (string, error) {
	if s == "" {
		return "", nil
	}
	switch s[0] {
	case '"':
		end, err := findDoubleQuoteEnd(s)
		if err != nil {
			return "", err
		}
		if junk := strings.TrimSpace(s[end+1:]); junk != "" && !strings.HasPrefix(junk, "#") {
			return "", fmt.Errorf("unexpected content after quoted string: %q", s[end+1:])
		}
		return s[:end+1], nil
	case '\'':
		end, err := findSingleQuoteEnd(s)
		if err != nil {
			return "", err
		}
		if junk := strings.TrimSpace(s[end+1:]); junk != "" && !strings.HasPrefix(junk, "#") {
			return "", fmt.Errorf("unexpected content after quoted string: %q", s[end+1:])
		}
		return s[:end+1], nil
	}
	for i := 0; i < len(s); i++ {
		if s[i] == '#' && (i == 0 || s[i-1] == ' ' || s[i-1] == '\t') {
			s = s[:i]
			break
		}
	}
	return strings.TrimSpace(s), nil
}

func findDoubleQuoteEnd(s string) (int, error) {
	for i := 1; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++ // skip escaped char
			if i >= len(s) {
				return -1, fmt.Errorf("unterminated double-quoted string")
			}
		case '"':
			return i, nil
		}
	}
	return -1, fmt.Errorf("unterminated double-quoted string")
}

func findSingleQuoteEnd(s string) (int, error) {
	for i := 1; i < len(s); i++ {
		if s[i] == '\'' {
			if i+1 < len(s) && s[i+1] == '\'' {
				i++ // '' escape
				continue
			}
			return i, nil
		}
	}
	return -1, fmt.Errorf("unterminated single-quoted string")
}

// scalarFrom converts a value part (already comment-free) to its Go type.
func scalarFrom(s string) (any, error) {
	s = strings.TrimSpace(s)
	switch s {
	case "", "~", "null", "Null", "NULL":
		return nil, nil
	}
	if s[0] == '"' {
		end, err := findDoubleQuoteEnd(s)
		if err != nil {
			return nil, err
		}
		var b strings.Builder
		for i := 1; i < end; i++ {
			c := s[i]
			if c != '\\' {
				b.WriteByte(c)
				continue
			}
			i++
			if i >= end {
				return nil, fmt.Errorf("bad escape in %q", s)
			}
			switch e := s[i]; e {
			case 'n':
				b.WriteByte('\n')
			case 't':
				b.WriteByte('\t')
			case 'r':
				b.WriteByte('\r')
			case '"', '\\', '/':
				b.WriteByte(e)
			default:
				return nil, fmt.Errorf("unsupported escape \\%c in %q", e, s)
			}
		}
		return b.String(), nil
	}
	if s[0] == '\'' {
		end, err := findSingleQuoteEnd(s)
		if err != nil {
			return nil, err
		}
		var b strings.Builder
		for i := 1; i < end; i++ {
			if s[i] == '\'' && i+1 < end && s[i+1] == '\'' {
				b.WriteByte('\'')
				i++
				continue
			}
			b.WriteByte(s[i])
		}
		return b.String(), nil
	}
	if n, err := strconv.Atoi(s); err == nil {
		return n, nil
	}
	switch strings.ToLower(s) {
	case "true", "yes", "on": // YAML 1.1 booleans (Psych-compatible)
		return true, nil
	case "false", "no", "off":
		return false, nil
	}
	return s, nil
}
