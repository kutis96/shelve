// Package markdown renders the kramdown/GFM subset used by
// oneday.comesfrom.space into HTML (FR-6).
//
// The oracle (Jekyll's own output — `make oracle`) is the ground truth for
// expected markup; the confirmed rendering facts are listed in
// docs/jelly-surface.md §Markdown.
//
// Strategy: goldmark (CommonMark + GFM) as the base engine, with targeted
// renderers/preprocessing for the kramdown-specific facts in use:
//
//   - image attribute syntax  ![alt](url){:.class}   → raw <img> (preprocess)
//   - GFM task lists                                          → kramdown classes
//   - footnotes                                               → kramdown markup
//   - code blocks without a language                          → highlighter-rouge class
//   - heading auto-IDs (goldmark WithAutoHeadingID already
//     matches the oracle: "Unfinished Bits" → id="unfinished-bits")
//
// Known accepted deviation: named entities in text such as &ndash; are
// decoded by goldmark to the character (–) while the oracle keeps the
// entity. Semantically identical HTML; the oracle diff normalizes entities
// when comparing text.
package markdown

import (
	"bytes"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	gast "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/renderer/html"
	"github.com/yuin/goldmark/util"
)

// Render converts a raw markdown body into HTML.
func Render(raw string) (string, error) {
	var sb strings.Builder
	if err := converter().Convert([]byte(preprocess(raw)), &sb); err != nil {
		return "", err
	}
	// kramdown re-serializes void elements self-closed; goldmark passes raw
	// HTML through verbatim, so normalize after rendering.
	return selfCloseVoid(sb.String()), nil
}

// Extensions: only what the site uses (closed subset). Deliberately NOT
// extension.GFM — its Linkify turns bare URLs into links (oracle fact:
// esp-thermal-camera keeps "https://anything.anywhere" as plain text) and
// Table is unused. Strikethrough + TaskList are both in use.
var shared = goldmark.New(
	goldmark.WithExtensions(extension.Strikethrough, extension.TaskList, extension.Footnote),
	goldmark.WithParserOptions(parser.WithAutoHeadingID()),
	goldmark.WithRendererOptions(
		html.WithUnsafe(),
		html.WithXHTML(),
		// NOTE: goldmark registers node renderers in DESCENDING priority
		// order and the last registration for a kind wins — so a LOW
		// priority (100) overrides both the default HTML renderer (1000)
		// and extension renderers (500). Verified against
		// goldmark/renderer/renderer.go.
		renderer.WithNodeRenderers(util.Prioritized(kramdownRenderers{}, 100)),
	),
)

func converter() goldmark.Markdown { return shared }

// ---------------------------------------------------------------------------
// Preprocessing: mailto autolinks, then kramdown image attribute syntax
// ---------------------------------------------------------------------------

// mailtoRE matches <mailto:ADDR> — the only autolink form in use.
var mailtoRE = regexp.MustCompile(`<mailto:([^<>\s]+)>`)

// imageLineRE matches a WHOLE-LINE markdown image with optional kramdown
// attributes. Only standalone images are rewritten (oracle fact: every site
// image is its own paragraph); inline ones fall through to goldmark's native
// renderer, which already wraps them in <p>.
var imageLineRE = regexp.MustCompile(`^!\[([^\]]*)\]\(([^)]*)\)(?:\{([^}]*)\})?$`)

func preprocess(src string) string {
	// Oracle fact (contact.html): kramdown's link TEXT is the bare address,
	// while goldmark includes "mailto:" in it. Rewrite to an explicit markdown
	// link before parsing; also keeps the region extractor from seeing a tag.
	src = mailtoRE.ReplaceAllStringFunc(src, func(m string) string {
		addr := m[len("<mailto:") : len(m)-1]
		return "[" + addr + "](mailto:" + addr + ")"
	})

	// Standalone images: kramdown renders them as <p><img … /></p>. A raw-HTML
	// <img> would be a block to goldmark (no paragraph), so emit the wrapper.
	lines := strings.Split(src, "\n")
	for i, line := range lines {
		t := strings.TrimSpace(line)
		if !strings.HasPrefix(t, "![") {
			continue
		}
		m := imageLineRE.FindStringSubmatch(t)
		if m == nil {
			continue
		}
		attrs := strings.TrimPrefix(m[3], ":") // kramdown: {: .class #id k=v}
		lines[i] = "<p>" + kramdownImg(m[1], m[2], attrs) + "</p>"
	}
	return strings.Join(lines, "\n")
}

// kramdownImg builds the oracle <img> markup for ![alt](url){#id .class k=v}.
// Oracle attribute order: src, alt, then id/class/others.
func kramdownImg(alt, url, attrs string) string {
	classes := []string{}
	id := ""
	var extra [][2]string
	for _, tok := range strings.Fields(attrs) {
		switch {
		case strings.HasPrefix(tok, "."):
			classes = append(classes, tok[1:])
		case strings.HasPrefix(tok, "#"):
			id = tok[1:]
		case strings.Contains(tok, "="):
			k, v, _ := strings.Cut(tok, "=")
			extra = append(extra, [2]string{k, v})
		}
	}
	var b strings.Builder
	b.WriteString(`<img src="`)
	b.WriteString(escapeAttr(url))
	b.WriteString(`" alt="`)
	b.WriteString(escapeAttr(alt))
	b.WriteString(`"`)
	if id != "" {
		b.WriteString(` id="`)
		b.WriteString(escapeAttr(id))
		b.WriteString(`"`)
	}
	if len(classes) > 0 {
		b.WriteString(` class="`)
		b.WriteString(strings.Join(classes, " "))
		b.WriteString(`"`)
	}
	for _, kv := range extra {
		b.WriteString(` `)
		b.WriteString(kv[0])
		b.WriteString(`="`)
		b.WriteString(escapeAttr(kv[1]))
		b.WriteString(`"`)
	}
	b.WriteString(` />`)
	return b.String()
}

func escapeAttr(s string) string {
	return strings.NewReplacer(
		"&", "&amp;",
		`"`, "&quot;",
		"<", "&lt;",
		">", "&gt;",
	).Replace(s)
}

// ---------------------------------------------------------------------------
// Custom renderers: kramdown-specific markup (oracle-verified)
// ---------------------------------------------------------------------------

// renderSmartQuotedText mirrors goldmark's default text renderer but applies
// kramdown's smart quotes to the text value first. Code spans and raw HTML are
// separate node types and never reach this function — matching kramdown, which
// smart-quotes text elements only.
//
// Order matters and follows kramdown: smart quotes apply at PARSE time (to the
// raw text, so entity references like &#39; do not become quote characters),
// while entity resolution and HTML escaping happen at OUTPUT time — exactly
// what goldmark's default writer does, so we delegate to it.
func renderSmartQuotedText(w util.BufWriter, source []byte, n ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkContinue, nil
	}
	t := n.(*ast.Text)
	value := t.Segment.Value(source)
	if t.IsRaw() {
		html.DefaultWriter.RawWrite(w, value)
	} else {
		// Quotes first (their rules look ahead at literal dots), then
		// typographic symbols — kramdown applies both at parse time.
		html.DefaultWriter.Write(w, []byte(typographicSymbols(smartQuotes(string(value)))))
	}
	if t.HardLineBreak() {
		_, _ = w.WriteString("<br />\n") // XHTML mode (html.WithXHTML)
	} else if t.SoftLineBreak() {
		_ = w.WriteByte('\n')
	}
	return ast.WalkContinue, nil
}

type kramdownRenderers struct{}

// RegisterFuncs implements renderer.NodeRenderer.RegisterFuncs.
func (kramdownRenderers) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	reg.Register(ast.KindText, renderSmartQuotedText)
	reg.Register(ast.KindList, renderList)
	reg.Register(ast.KindCodeSpan, renderCodeSpan)
	reg.Register(ast.KindListItem, renderListItem)
	reg.Register(gast.KindTaskCheckBox, renderTaskCheckBox)
	reg.Register(ast.KindCodeBlock, renderPlainCodeBlock)
	reg.Register(ast.KindFencedCodeBlock, renderFencedCodeBlock)
	reg.Register(gast.KindFootnoteLink, renderFootnoteLink)
	reg.Register(gast.KindFootnoteBacklink, renderFootnoteBacklink)
	reg.Register(gast.KindFootnote, renderFootnote)
	reg.Register(gast.KindFootnoteList, renderFootnoteList)
}

// Task list markup follows kramdown-parser-gfm's parse_list (verified in
// gem source + oracle): a task item is one whose first paragraph starts with
// "[ ] "/"[x] "; once ANY direct item of the list is a task, ALL items from
// that point on get class="task-list-item" — plain siblings included — and
// the list itself gets class="task-list". Items before the first checkbox
// stay plain.
func renderListItem(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	li := node.(*ast.ListItem)
	if entering && listItemClass(li) != "" {
		_, _ = w.WriteString(`<li class="task-list-item">`)
	} else if entering {
		_, _ = w.WriteString(`<li>`)
	} else {
		_, _ = w.WriteString("</li>\n")
	}
	return ast.WalkContinue, nil
}

// listItemClass returns the class for a ListItem per the accumulation rule,
// or "" when it stays plain.
func listItemClass(li *ast.ListItem) string {
	parent, ok := li.Parent().(*ast.List)
	if !ok {
		return ""
	}
	firstTask := -1
	idx := 0
	for c := parent.FirstChild(); c != nil; c = c.NextSibling() {
		childLI, isLI := c.(*ast.ListItem)
		if !isLI {
			continue
		}
		if firstTask < 0 && isTaskItem(childLI) {
			firstTask = idx
		}
		idx++
	}
	if firstTask >= 0 && itemIndex(parent, li) >= firstTask {
		return "task-list-item"
	}
	return ""
}

func itemIndex(list *ast.List, li ast.Node) int {
	i := 0
	for c := list.FirstChild(); c != nil; c = c.NextSibling() {
		if _, isLI := c.(*ast.ListItem); isLI {
			if c == li {
				return i
			}
			i++
		}
	}
	return -1
}

// isTaskItem: first child block starts with a TaskCheckBox (goldmark's shape
// for "- [ ] text" / "- [x] text": ListItem → TextBlock → TaskCheckBox, Text;
// matching the gfm parser's leading-marker regex).
func isTaskItem(li *ast.ListItem) bool {
	c := li.FirstChild()
	if c == nil {
		return false
	}
	switch c.(type) {
	case *ast.Paragraph, *ast.TextBlock:
	default:
		return false
	}
	_, ok := c.FirstChild().(*gast.TaskCheckBox)
	return ok
}

// Task checkbox: the oracle's exact input element.
func renderTaskCheckBox(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkContinue, nil
	}
	n := node.(*gast.TaskCheckBox)
	// Oracle fact (projects/list.html): NO space between the input and the
	// item text, checked or unchecked.
	if n.IsChecked {
		_, _ = w.WriteString(`<input type="checkbox" class="task-list-item-checkbox" disabled="disabled" checked="checked" />`)
	} else {
		_, _ = w.WriteString(`<input type="checkbox" class="task-list-item-checkbox" disabled="disabled" />`)
	}
	return ast.WalkContinue, nil
}

// Indented (unfenced) code blocks: plain <pre><code>. Owner decision
// 2026-11-30: no syntax highlighting — the oracle's Rouge spans are not
// reproduced; content stays raw.
func renderPlainCodeBlock(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if entering {
		_, _ = w.WriteString(`<pre><code>`)
		writeCodeLines(w, source, node)
	} else {
		_, _ = w.WriteString("</code></pre>\n")
	}
	return ast.WalkContinue, nil
}

// Fenced code: plain <pre><code>, with a language class when one is given.
// (Owner decision 2026-11-30: no syntax highlighting — the oracle's Rouge
// spans are not reproduced; content stays raw.)
func renderFencedCodeBlock(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	n := node.(*ast.FencedCodeBlock)
	if entering {
		_, _ = w.WriteString(`<pre><code`)
		if lang := n.Language(source); lang != nil {
			_, _ = w.WriteString(` class="language-`)
			_, _ = w.Write(lang)
			_, _ = w.WriteString(`"`)
		}
		_, _ = w.WriteString(`>`)
		writeCodeLines(w, source, node)
	} else {
		_, _ = w.WriteString("</code></pre>\n")
	}
	return ast.WalkContinue, nil
}

// Inline code: kramdown emits the plaintext highlighter class even without a
// highlighter (oracle fact: every non-Rouge inline code carries it).
func renderCodeSpan(w util.BufWriter, source []byte, n ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		_, _ = w.WriteString(`</code>`)
		return ast.WalkContinue, nil
	}
	c := n.(*ast.CodeSpan)
	_, _ = w.WriteString(`<code class="language-plaintext highlighter-rouge">`)
	// CodeSpan is an inline node: content lives in child Text segments (no
	// Lines()). Newlines inside a code span become spaces, goldmark-style.
	for c2 := c.FirstChild(); c2 != nil; c2 = c2.NextSibling() {
		value := c2.(*ast.Text).Segment.Value(source)
		if bytes.HasSuffix(value, []byte("\n")) {
			html.DefaultWriter.RawWrite(w, value[:len(value)-1])
			html.DefaultWriter.RawWrite(w, []byte(" "))
		} else {
			html.DefaultWriter.RawWrite(w, value)
		}
	}
	return ast.WalkSkipChildren, nil
}

// Lists: kramdown-parser-gfm adds class="task-list" when any direct item is
// a task (see listItemClass for the full rule).
func renderList(w util.BufWriter, source []byte, n ast.Node, entering bool) (ast.WalkStatus, error) {
	l := n.(*ast.List)
	tag := "ul"
	if l.IsOrdered() {
		tag = "ol"
	}
	if entering {
		_ = w.WriteByte('<')
		_, _ = w.WriteString(tag)
		if tag == "ol" && l.Start != 1 {
			fmt.Fprintf(w, ` start="%d"`, l.Start)
		}
		for c := l.FirstChild(); c != nil; c = c.NextSibling() {
			if li, ok := c.(*ast.ListItem); ok && isTaskItem(li) {
				_, _ = w.WriteString(` class="task-list"`)
				break
			}
		}
		_, _ = w.WriteString(">\n")
	} else {
		_, _ = w.WriteString("</")
		_, _ = w.WriteString(tag)
		_, _ = w.WriteString(">\n")
	}
	return ast.WalkContinue, nil
}

// writeCodeLines writes code content RAW (no escaping) — the oracle keeps
// raw quote characters inside code blocks (verified at byte level; 0
// quote entities in the site's HTML).
func writeCodeLines(w util.BufWriter, source []byte, n ast.Node) {
	l := n.Lines().Len()
	for i := range l {
		line := n.Lines().At(i)
		_, _ = w.Write(line.Value(source))
	}
}

// Footnote reference: <sup id="fnref:N" role="doc-noteref"><a href="#fn:N"
// class="footnote" rel="footnote">N</a></sup>
func renderFootnoteLink(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkContinue, nil
	}
	n := node.(*gast.FootnoteLink)
	is := strconv.Itoa(n.Index)
	_, _ = w.WriteString(`<sup id="fnref:` + is + `" role="doc-noteref">` +
		`<a href="#fn:` + is + `" class="footnote" rel="footnote">` + is + `</a></sup>`)
	return ast.WalkContinue, nil
}

// Footnote backlink inside the definition.
func renderFootnoteBacklink(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkContinue, nil
	}
	n := node.(*gast.FootnoteBacklink)
	is := strconv.Itoa(n.Index)
	// Oracle fact: bare &#8617; (no U+FE0E variation selector).
	_, _ = w.WriteString(`&#160;<a href="#fnref:` + is + `" class="reversefootnote" role="doc-backlink">&#8617;</a>`)
	return ast.WalkContinue, nil
}

// One footnote definition: <li id="fn:N" role="doc-endnote">…</li>
func renderFootnote(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	n := node.(*gast.Footnote)
	is := strconv.Itoa(n.Index)
	if entering {
		_, _ = w.WriteString(`<li id="fn:` + is + `" role="doc-endnote">
`)
	} else {
		_, _ = w.WriteString("</li>\n")
	}
	return ast.WalkContinue, nil
}

// Footnote block: <div class="footnotes" role="doc-endnotes"><ol>…</ol></div>
// (unlike goldmark's default, the oracle has no <hr> inside).
func renderFootnoteList(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if entering {
		_, _ = w.WriteString(`<div class="footnotes" role="doc-endnotes">
<ol>
`)
	} else {
		_, _ = w.WriteString("</ol>\n</div>\n")
	}
	return ast.WalkContinue, nil
}
