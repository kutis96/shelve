package liquid

import (
	"fmt"
	"strconv"
	"strings"
)

// ---------------------------------------------------------------------------
// AST
// ---------------------------------------------------------------------------

type node interface{ isNode() }

type textNode struct{ s string }
type outputNode struct {
	expr *expr
	pos  int
}
type ifNode struct {
	branches []ifBranch
	elseBody []node
	pos      int
}
type ifBranch struct {
	cond *condition
	body []node
}
type unlessNode struct {
	cond *condition
	body []node
	pos  int
}
type forNode struct {
	varName  string
	iterable *expr
	body     []node
	pos      int
}
type assignNode struct {
	name string
	expr *expr
	pos  int
}
type includeNode struct {
	file string
	pos  int
}
type linkNode struct {
	path string
	pos  int
}

func (textNode) isNode()    {}
func (outputNode) isNode()  {}
func (ifNode) isNode()      {}
func (unlessNode) isNode()  {}
func (forNode) isNode()     {}
func (assignNode) isNode()  {}
func (includeNode) isNode() {}
func (linkNode) isNode()    {}

// ---------------------------------------------------------------------------
// Expressions / conditions
// ---------------------------------------------------------------------------

type valKind int

const (
	valLiteral valKind = iota
	valVar
)

type expr struct {
	kind    valKind
	literal any     // when valLiteral: string, int64, float64, bool, nil
	path    []string // when valVar: dotted segments
	filters []filterCall
}

type filterCall struct {
	name string
	args []expr
}

// condition is a comparison optionally chained with `or` (right side in alt).
type condition struct {
	left  *expr
	op    string // "", "==", "!=", ">", "<", ">=", "<="
	right *expr
	alt   *condition // the `or` alternative, if any
}

// ---------------------------------------------------------------------------
// Parser
// ---------------------------------------------------------------------------

type parser struct {
	toks []token
	i    int
}

func parse(toks []token) ([]node, error) {
	p := &parser{toks: toks}
	body, err := p.parseBody("else", "endif", "endunless", "endfor")
	if err != nil {
		return nil, err
	}
	if p.i < len(p.toks) {
		t := p.toks[p.i]
		return nil, fmt.Errorf("liquid: unexpected %q at offset %d (missing end tag?)", t.text, t.pos)
	}
	return body, nil
}

// parseBody parses nodes until an action token whose tag is in stops.
func (p *parser) parseBody(stops ...string) ([]node, error) {
	var body []node
	for p.i < len(p.toks) {
		t := p.toks[p.i]
		switch t.kind {
		case tkText:
			body = append(body, textNode{s: t.text})
			p.i++
		case tkOutput:
			e, err := parseExpr(t.text)
			if err != nil {
				return nil, fmt.Errorf("liquid at offset %d: %w", t.pos, err)
			}
			body = append(body, outputNode{expr: e, pos: t.pos})
			p.i++
		case tkAction:
			tag := strings.Fields(t.text)[0]
			for _, s := range stops {
				if tag == s {
					return body, nil // leave the stop token for the caller
				}
			}
			n, err := p.parseTag(t)
			if err != nil {
				return nil, err
			}
			body = append(body, n)
		}
	}
	return body, nil
}

func (p *parser) parseTag(t token) (node, error) {
	// Consume the opening tag token so parseBody sub-bodies don't re-parse it.
	p.i++
	fields := strings.Fields(t.text)
	tag := fields[0]
	rest := strings.TrimSpace(strings.TrimPrefix(t.text, tag))
	switch tag {
	case "if":
		cond, err := parseCondition(rest)
		if err != nil {
			return nil, fmt.Errorf("liquid at offset %d: if: %w", t.pos, err)
		}
		body, err := p.parseBody("else", "endif")
		if err != nil {
			return nil, err
		}
		n := ifNode{branches: []ifBranch{{cond: cond, body: body}}, pos: t.pos}
		if p.i < len(p.toks) && strings.Fields(p.toks[p.i].text)[0] == "else" {
			p.i++ // consume else
			elseBody, err := p.parseBody("endif")
			if err != nil {
				return nil, err
			}
			n.elseBody = elseBody
		}
		if p.i >= len(p.toks) || strings.Fields(p.toks[p.i].text)[0] != "endif" {
			return nil, fmt.Errorf("liquid at offset %d: if without endif", t.pos)
		}
		p.i++ // consume endif
		return n, nil

	case "unless":
		cond, err := parseCondition(rest)
		if err != nil {
			return nil, fmt.Errorf("liquid at offset %d: unless: %w", t.pos, err)
		}
		body, err := p.parseBody("endunless")
		if err != nil {
			return nil, err
		}
		if p.i >= len(p.toks) || strings.Fields(p.toks[p.i].text)[0] != "endunless" {
			return nil, fmt.Errorf("liquid at offset %d: unless without endunless", t.pos)
		}
		p.i++ // consume endunless
		return unlessNode{cond: cond, body: body, pos: t.pos}, nil

	case "for":
		// for <var> in <expr>
		parts := strings.SplitN(rest, " in ", 2)
		if len(parts) != 2 {
			return nil, fmt.Errorf("liquid at offset %d: for: expected \"for <var> in <expr>\"", t.pos)
		}
		varName := strings.TrimSpace(parts[0])
		iterable, err := parseExpr(strings.TrimSpace(parts[1]))
		if err != nil {
			return nil, fmt.Errorf("liquid at offset %d: for: %w", t.pos, err)
		}
		body, err := p.parseBody("endfor")
		if err != nil {
			return nil, err
		}
		if p.i >= len(p.toks) || strings.Fields(p.toks[p.i].text)[0] != "endfor" {
			return nil, fmt.Errorf("liquid at offset %d: for without endfor", t.pos)
		}
		p.i++ // consume endfor
		return forNode{varName: varName, iterable: iterable, body: body, pos: t.pos}, nil

	case "assign":
		// assign <name> = <expr>
		eq := strings.Index(rest, "=")
		if eq < 0 {
			return nil, fmt.Errorf("liquid at offset %d: assign: expected \"<name> = <expr>\"", t.pos)
		}
		name := strings.TrimSpace(rest[:eq])
		exprStr := strings.TrimSpace(strings.TrimPrefix(rest[eq:], "="))
		e, err := parseExpr(exprStr)
		if err != nil {
			return nil, fmt.Errorf("liquid at offset %d: assign: %w", t.pos, err)
		}
		return assignNode{name: name, expr: e, pos: t.pos}, nil

	case "include":
		return includeNode{file: rest, pos: t.pos}, nil

	case "link":
		return linkNode{path: rest, pos: t.pos}, nil

	default:
		return nil, fmt.Errorf("liquid at offset %d: unsupported tag %q (closed subset — see docs/jelly-surface.md)", t.pos, tag)
	}
}

// ---------------------------------------------------------------------------
// Expression parsing
// ---------------------------------------------------------------------------

func parseExpr(s string) (*expr, error) {
	parts := splitTopLevel(s, '|')
	baseStr := strings.TrimSpace(parts[0])
	lit, isLit, err := parseLiteral(baseStr)
	if err != nil {
		return nil, err
	}
	e := &expr{}
	if isLit {
		e.kind = valLiteral
		e.literal = lit
	} else {
		e.kind = valVar
		segs := strings.Split(baseStr, ".")
		for _, seg := range segs {
			if !isIdent(seg) {
				return nil, fmt.Errorf("invalid variable %q", baseStr)
			}
		}
		e.path = segs
	}
	for _, f := range parts[1:] {
		fc, err := parseFilter(strings.TrimSpace(f))
		if err != nil {
			return nil, err
		}
		e.filters = append(e.filters, fc)
	}
	return e, nil
}

func parseFilter(s string) (filterCall, error) {
	name, argStr, _ := strings.Cut(s, ":")
	fc := filterCall{name: strings.TrimSpace(name)}
	if argStr != "" {
		for _, a := range splitTopLevel(argStr, ',') {
			ae, err := parseExpr(strings.TrimSpace(a))
			if err != nil {
				return fc, fmt.Errorf("filter %q: bad argument %q: %v", fc.name, a, err)
			}
			fc.args = append(fc.args, *ae)
		}
	}
	return fc, nil
}

func parseCondition(s string) (*condition, error) {
	// Split on top-level `or` keywords (word-boundary aware).
	parts := splitTopLevelWords(s, "or")
	first, err := parseComparison(parts[0])
	if err != nil {
		return nil, err
	}
	c := first
	for _, p := range parts[1:] {
		next, err := parseComparison(p)
		if err != nil {
			return nil, err
		}
		c.alt = next
	}
	return c, nil
}

func parseComparison(s string) (*condition, error) {
	s = strings.TrimSpace(s)
	for _, op := range []string{">=", "<=", "==", "!=", ">", "<"} {
		if i := indexTopLevelOp(s, op); i >= 0 {
			left, err := parseExpr(strings.TrimSpace(s[:i]))
			if err != nil {
				return nil, err
			}
			right, err := parseExpr(strings.TrimSpace(s[i+len(op):]))
			if err != nil {
				return nil, err
			}
			return &condition{left: left, op: op, right: right}, nil
		}
	}
	e, err := parseExpr(s)
	if err != nil {
		return nil, err
	}
	return &condition{left: e}, nil
}

// ---------------------------------------------------------------------------
// Splitting helpers (quote-aware)
// ---------------------------------------------------------------------------

// splitTopLevel splits s on sep, ignoring separators inside quotes.
func splitTopLevel(s string, sep byte) []string {
	var out []string
	depth := 0
	var quote byte
	start := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '\'' || c == '"':
			quote = c
		case c == '(' :
			depth++
		case c == ')':
			depth--
		case c == sep && depth == 0:
			out = append(out, s[start:i])
			start = i + 1
		}
	}
	out = append(out, s[start:])
	return out
}

// splitTopLevelWords splits s on a whole-word keyword at top level.
func splitTopLevelWords(s, kw string) []string {
	var out []string
	quote := byte(0)
	start := 0
	for i := 0; i+len(kw) <= len(s); i++ {
		c := s[i]
		if quote != 0 {
			if c == quote {
				quote = 0
			}
			continue
		}
		if c == '\'' || c == '"' {
			quote = c
			continue
		}
		if s[i:i+len(kw)] == kw && (i == 0 || !isIdentChar(s[i-1])) && (i+len(kw) == len(s) || !isIdentChar(s[i+len(kw)])) {
			out = append(out, s[start:i])
			start = i + len(kw)
			i += len(kw) - 1
		}
	}
	out = append(out, s[start:])
	return out
}

func indexTopLevelOp(s, op string) int {
	quote := byte(0)
	for i := 0; i+len(op) <= len(s); i++ {
		c := s[i]
		if quote != 0 {
			if c == quote {
				quote = 0
			}
			continue
		}
		if c == '\'' || c == '"' {
			quote = c
			continue
		}
		if s[i:i+len(op)] == op && (i == 0 || !isIdentChar(s[i-1])) && (i+len(op) == len(s) || !isIdentChar(s[i+len(op)])) {
			return i
		}
	}
	return -1
}

func isIdent(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if !isIdentChar(s[i]) {
			return false
		}
	}
	return true
}

func isIdentChar(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_'
}

// parseLiteral parses a literal value (quoted string, number, nil/true/false).
func parseLiteral(s string) (any, bool, error) {
	s = strings.TrimSpace(s)
	if len(s) >= 2 && (s[0] == '\'' || s[0] == '"') && s[len(s)-1] == s[0] {
		// Liquid unescapes quote characters and backslashes in string literals.
		inner := s[1 : len(s)-1]
		inner = strings.NewReplacer(`\"`, `"`, `\'`, `'`, `\\`, `\`).Replace(inner)
		return inner, true, nil
	}
	switch s {
	case "nil", "null":
		return nil, true, nil
	case "true":
		return true, true, nil
	case "false":
		return false, true, nil
	}
	if n, err := strconv.ParseInt(s, 10, 64); err == nil {
		return n, true, nil
	}
	if f, err := strconv.ParseFloat(s, 64); err == nil {
		return f, true, nil
	}
	return nil, false, nil
}
