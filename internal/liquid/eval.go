package liquid

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// scope is a chain of variable maps (outer → inner).
type scope struct {
	vars   map[string]any
	parent *scope
}

func (s *scope) get(name string) any {
	for sc := s; sc != nil; sc = sc.parent {
		if v, ok := sc.vars[name]; ok {
			return v
		}
	}
	return nil
}

// set stores in the innermost scope that already contains name (Liquid
// assign semantics: reassignment updates the existing binding), otherwise
// in the current scope.
func (s *scope) set(name string, v any) {
	for sc := s; sc != nil; sc = sc.parent {
		if _, ok := sc.vars[name]; ok {
			sc.vars[name] = v
			return
		}
	}
	s.vars[name] = v
}

type evaluator struct {
	e  *Engine
	sc *scope
}

// renderBody renders a node list to its string output.
func (ev *evaluator) renderBody(body []node) (string, error) {
	var sb strings.Builder
	for _, n := range body {
		s, err := ev.renderNode(n)
		if err != nil {
			return "", err
		}
		sb.WriteString(s)
	}
	return sb.String(), nil
}

func (ev *evaluator) renderNode(n node) (string, error) {
	switch v := n.(type) {
	case textNode:
		return v.s, nil

	case outputNode:
		val, err := ev.evalExpr(v.expr)
		if err != nil {
			return "", fmt.Errorf("at offset %d: %w", v.pos, err)
		}
		return toString(val), nil

	case ifNode:
		for _, b := range v.branches {
			ok, err := ev.evalCondition(b.cond)
			if err != nil {
				return "", fmt.Errorf("at offset %d: %w", v.pos, err)
			}
			if ok {
				return ev.renderBody(b.body)
			}
		}
		return ev.renderBody(v.elseBody)

	case unlessNode:
		ok, err := ev.evalCondition(v.cond)
		if err != nil {
			return "", fmt.Errorf("at offset %d: %w", v.pos, err)
		}
		if ok {
			return "", nil
		}
		return ev.renderBody(v.body)

	case forNode:
		val, err := ev.evalExpr(v.iterable)
		if err != nil {
			return "", fmt.Errorf("at offset %d: %w", v.pos, err)
		}
		items, ok := val.([]any)
		if !ok {
			return "", nil // Liquid: iterating a non-list yields nothing
		}
		child := &scope{vars: map[string]any{}, parent: ev.sc}
		var sb strings.Builder
		for _, item := range items {
			child.vars[v.varName] = item
			ev.sc = child
			s, err := ev.renderBody(v.body)
			if err != nil {
				return "", fmt.Errorf("at offset %d: %w", v.pos, err)
			}
			sb.WriteString(s)
		}
		ev.sc = child.parent
		return sb.String(), nil

	case assignNode:
		val, err := ev.evalExpr(v.expr)
		if err != nil {
			return "", fmt.Errorf("at offset %d: %w", v.pos, err)
		}
		ev.sc.set(v.name, val)
		return "", nil

	case includeNode:
		out, err := ev.e.renderInclude(v.file, ev.sc)
		if err != nil {
			return "", fmt.Errorf("at offset %d: %w", v.pos, err)
		}
		return out, nil

	case linkNode:
		url, err := ev.e.resolveLink(v.path)
		if err != nil {
			return "", fmt.Errorf("at offset %d: %w", v.pos, err)
		}
		return url, nil
	}
	return "", fmt.Errorf("unknown node type %T", n)
}

// ---------------------------------------------------------------------------
// Expressions / conditions
// ---------------------------------------------------------------------------

func (ev *evaluator) evalExpr(e *expr) (any, error) {
	var val any
	if e.kind == valLiteral {
		val = e.literal
	} else {
		val = ev.lookupPath(e.path)
	}
	for i, fc := range e.filters {
		args := make([]any, len(fc.args))
		for j, a := range fc.args {
			v, err := ev.evalExpr(&a)
			if err != nil {
				return nil, err
			}
			args[j] = v
		}
		var err error
		val, err = applyFilter(fc.name, args, val)
		if err != nil {
			return nil, fmt.Errorf("filter %q (step %d): %w", fc.name, i, err)
		}
	}
	return val, nil
}

func (ev *evaluator) lookupPath(path []string) any {
	if len(path) == 0 {
		return nil
	}
	// First segment resolves through the scope chain; the rest through maps.
	cur := ev.sc.get(path[0])
	for _, seg := range path[1:] {
		m, ok := asMap(cur)
		if !ok {
			return nil
		}
		cur = m[seg]
	}
	return cur
}

func (ev *evaluator) evalCondition(c *condition) (bool, error) {
	ok, err := ev.evalComparison(c)
	if err != nil {
		return false, err
	}
	if ok || c.alt == nil {
		return ok, nil
	}
	return ev.evalCondition(c.alt) // `or` chain
}

func (ev *evaluator) evalComparison(c *condition) (bool, error) {
	left, err := ev.evalExpr(c.left)
	if err != nil {
		return false, err
	}
	if c.op == "" {
		return truthy(left), nil
	}
	right, err := ev.evalExpr(c.right)
	if err != nil {
		return false, err
	}
	return compare(c.op, left, right)
}

// ---------------------------------------------------------------------------
// Value semantics (Liquid-compatible for this subset)
// ---------------------------------------------------------------------------

func truthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case string:
		return x != ""
	case int:
		return x != 0
	case int32:
		return x != 0
	case int64:
		return x != 0
	case float64:
		return x != 0
	default:
		return true
	}
}

func compare(op string, a, b any) (bool, error) {
	if na, okA := asNumber(a); okA {
		if nb, okB := asNumber(b); okB {
			switch op {
			case "==":
				return na == nb, nil
			case "!=":
				return na != nb, nil
			case ">":
				return na > nb, nil
			case "<":
				return na < nb, nil
			case ">=":
				return na >= nb, nil
			case "<=":
				return na <= nb, nil
			}
		}
	}
	sa, sb := toString(a), toString(b)
	switch op {
	case "==":
		return sa == sb, nil
	case "!=":
		return sa != sb, nil
	default:
		return false, fmt.Errorf("unsupported comparison %q for non-numeric values", op)
	}
}

func asNumber(v any) (float64, bool) {
	switch x := v.(type) {
	case int:
		return float64(x), true
	case int32:
		return float64(x), true
	case int64:
		return float64(x), true
	case float64:
		return x, true
	}
	return 0, false
}

func asMap(v any) (map[string]any, bool) {
	m, ok := v.(map[string]any)
	return m, ok
}

// toString converts a value to its Liquid output string.
func toString(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case bool:
		if x {
			return "true"
		}
		return "false"
	case int:
		return strconv.Itoa(x)
	case int32:
		return strconv.FormatInt(int64(x), 10)
	case int64:
		return strconv.FormatInt(x, 10)
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case time.Time:
		return x.Format(time.RFC3339)
	default:
		return "" // Liquid prints nothing for objects/collections
	}
}

// ---------------------------------------------------------------------------
// Filters (the closed set from docs/jelly-surface.md §Liquid filters)
// ---------------------------------------------------------------------------

var stripHTMLRE = regexp.MustCompile(`<[^>]*>`)

func applyFilter(name string, args []any, val any) (any, error) {
	switch name {
	case "escape":
		return escapeHTML(toString(val)), nil

	case "strip_html":
		return stripHTMLRE.ReplaceAllString(toString(val), ""), nil

	case "strip_newlines":
		s := strings.ReplaceAll(toString(val), "\r\n", "")
		return strings.ReplaceAll(s, "\n", ""), nil

	case "truncate":
		n := 50
		if len(args) > 0 {
			if f, ok := asNumber(args[0]); ok {
				n = int(f)
			}
		}
		// Liquid (liquid-4.0.4 standardfilters.rb): the RESULT is exactly
		// `length` bytes — input[0...(length-len(ellipsis))] + ellipsis.
		// Verified against the oracle: truncate:160 → 157 chars + "..." = 160.
		s := toString(val)
		if len(s) <= n {
			return s, nil
		}
		l := n - 3 // len("...")
		if l < 0 {
			l = 0
		}
		cut := s[:l]
		// Ruby slices bytes; back off to a UTF-8 boundary so we never emit an
		// invalid sequence (identical for this site's ASCII descriptions).
		for len(cut) > 0 && !utf8.RuneStart(cut[len(cut)-1]) {
			cut = cut[:len(cut)-1]
		}
		return cut + "...", nil

	case "prepend":
		if len(args) != 1 {
			return nil, fmt.Errorf("expected exactly 1 argument")
		}
		return toString(args[0]) + toString(val), nil

	case "replace":
		if len(args) != 2 {
			return nil, fmt.Errorf("expected exactly 2 arguments")
		}
		return strings.ReplaceAll(toString(val), toString(args[0]), toString(args[1])), nil

	case "date":
		if len(args) != 1 {
			return nil, fmt.Errorf("expected exactly 1 argument (format)")
		}
		t, ok := val.(time.Time)
		if !ok {
			return nil, fmt.Errorf("value is not a time")
		}
		return rubyDate(t, toString(args[0])), nil

	case "sort":
		prop := ""
		if len(args) > 0 {
			prop = toString(args[0])
		}
		items, ok := val.([]any)
		if !ok {
			return val, nil
		}
		out := make([]any, len(items))
		copy(out, items)
		sort.SliceStable(out, func(i, j int) bool {
			return sortKey(out[i], prop) < sortKey(out[j], prop)
		})
		return out, nil

	case "uniq":
		prop := ""
		if len(args) > 0 {
			prop = toString(args[0])
		}
		items, ok := val.([]any)
		if !ok {
			return val, nil
		}
		seen := map[string]bool{}
		var out []any
		for _, it := range items {
			k := sortKey(it, prop)
			if seen[k] {
				continue
			}
			seen[k] = true
			out = append(out, it)
		}
		return out, nil

	default:
		return nil, fmt.Errorf("unsupported filter %q (closed subset — see docs/jelly-surface.md)", name)
	}
}

func sortKey(v any, prop string) string {
	if prop == "" {
		return toString(v)
	}
	m, ok := v.(map[string]any)
	if !ok {
		return ""
	}
	return toString(m[prop])
}

// escapeHTML is Liquid's `escape`: & < > " ' .
func escapeHTML(s string) string {
	return strings.NewReplacer(
		"&", "&amp;",
		"<", "&lt;",
		">", "&gt;",
		`"`, "&quot;",
		"'", "&#39;",
	).Replace(s)
}

// rubyDate maps a Ruby strftime format to Go's layout and formats t.
// Supported tokens (the set used by this site plus the common ones):
// %Y %m %d %b %B %H %M %S; other %x sequences pass through as literals.
var rubyToGo = map[byte]string{
	'Y': "2006", 'y': "06",
	'm': "01", 'd': "02",
	'b': "Jan", 'B': "January",
	'H': "15", 'I': "03",
	'M': "04", 'S': "05",
}

func rubyDate(t time.Time, format string) string {
	// Note: Go's time package has no literal-quoting syntax — bare
	// characters pass through unchanged, so literal text can be copied
	// as-is. (Single quotes in a layout are literal quote characters.)
	var layout strings.Builder
	for i := 0; i < len(format); i++ {
		c := format[i]
		if c == '%' && i+1 < len(format) {
			i++
			if m, ok := rubyToGo[format[i]]; ok {
				layout.WriteString(m)
			} else if format[i] == '%' {
				layout.WriteByte('%')
			} else {
				layout.WriteByte('%')
				layout.WriteByte(format[i])
			}
			continue
		}
		layout.WriteByte(c)
	}
	return t.Format(layout.String())
}
