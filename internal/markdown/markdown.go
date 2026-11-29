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
	return sb.String(), nil
}

var shared = goldmark.New(
	goldmark.WithExtensions(extension.GFM, extension.Footnote),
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
// Preprocessing: kramdown image attribute syntax
// ---------------------------------------------------------------------------

// imageAttrRE matches ![alt](url){attrs} — the kramdown attribute syntax
// that goldmark cannot parse.
var imageAttrRE = regexp.MustCompile(`!\[[^\]]*\]\([^)]*\)\{[^}]*\}`)

// imagePartsRE decomposes a match into alt / url / attrs groups.
var imagePartsRE = regexp.MustCompile(`^!\[([^\]]*)\]\(([^)]*)\)\{([^}]*)\}$`)

func preprocess(src string) string {
	return imageAttrRE.ReplaceAllStringFunc(src, func(m string) string {
		parts := imagePartsRE.FindStringSubmatch(m)
		if parts == nil {
			return m
		}
		alt, url := parts[1], parts[2]
		attrs := strings.TrimPrefix(parts[3], ":") // kramdown: {: .class #id k=v}
		return kramdownImg(alt, url, attrs)
	})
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

type kramdownRenderers struct{}

// RegisterFuncs implements renderer.NodeRenderer.RegisterFuncs.
func (kramdownRenderers) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	reg.Register(ast.KindListItem, renderListItem)
	reg.Register(gast.KindTaskCheckBox, renderTaskCheckBox)
	reg.Register(ast.KindCodeBlock, renderPlainCodeBlock)
	reg.Register(ast.KindFencedCodeBlock, renderFencedCodeBlock)
	reg.Register(gast.KindFootnoteLink, renderFootnoteLink)
	reg.Register(gast.KindFootnoteBacklink, renderFootnoteBacklink)
	reg.Register(gast.KindFootnote, renderFootnote)
	reg.Register(gast.KindFootnoteList, renderFootnoteList)
}

// Task list items: <li class="task-list-item"> + the checkbox inline.
// (A task item is a ListItem whose inlines include a TaskCheckBox node.)
func renderListItem(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if entering {
		if hasTaskCheckBox(node) {
			_, _ = w.WriteString(`<li class="task-list-item">`)
		} else {
			_, _ = w.WriteString(`<li>`)
		}
	} else {
		_, _ = w.WriteString(`</li>\n`)
	}
	return ast.WalkContinue, nil
}

func hasTaskCheckBox(n ast.Node) bool {
	found := false
	_ = ast.Walk(n, func(child ast.Node, entering bool) (ast.WalkStatus, error) {
		if _, ok := child.(*gast.TaskCheckBox); ok {
			found = true
			return ast.WalkStop, nil
		}
		return ast.WalkContinue, nil
	})
	return found
}

// Task checkbox: the oracle's exact input element.
func renderTaskCheckBox(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkContinue, nil
	}
	n := node.(*gast.TaskCheckBox)
	if n.IsChecked {
		_, _ = w.WriteString(`<input type="checkbox" class="task-list-item-checkbox" disabled="disabled" checked="checked" /> `)
	} else {
		_, _ = w.WriteString(`<input type="checkbox" class="task-list-item-checkbox" disabled="disabled" /> `)
	}
	return ast.WalkContinue, nil
}

// Indented (unfenced) code blocks get the highlighter-rouge class.
func renderPlainCodeBlock(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if entering {
		_, _ = w.WriteString(`<pre><code class="language-plaintext highlighter-rouge">`)
		writeCodeLines(w, source, node)
	} else {
		_, _ = w.WriteString(`</code></pre>\n`)
	}
	return ast.WalkContinue, nil
}

// Fenced code: language class when a language is given, otherwise the
// highlighter-rouge fallback (oracle fact).
func renderFencedCodeBlock(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	n := node.(*ast.FencedCodeBlock)
	if entering {
		_, _ = w.WriteString(`<pre><code`)
		if lang := n.Language(source); lang != nil {
			_, _ = w.WriteString(` class="language-`)
			_, _ = w.Write(lang)
			_, _ = w.WriteString(`"`)
		} else {
			_, _ = w.WriteString(` class="language-plaintext highlighter-rouge"`)
		}
		_, _ = w.WriteString(`>`)
		writeCodeLines(w, source, node)
	} else {
		_, _ = w.WriteString(`</code></pre>\n`)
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
	_, _ = w.WriteString(`&#160;<a href="#fnref:` + is + `" class="reversefootnote" role="doc-backlink">&#8617;&#xfe0e;</a>`)
	return ast.WalkContinue, nil
}

// One footnote definition: <li id="fn:N" role="doc-endnote">…</li>
func renderFootnote(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	n := node.(*gast.Footnote)
	is := strconv.Itoa(n.Index)
	if entering {
		_, _ = w.WriteString(`<li id="fn:` + is + `" role="doc-endnote">\n`)
	} else {
		_, _ = w.WriteString(`</li>\n`)
	}
	return ast.WalkContinue, nil
}

// Footnote block: <div class="footnotes" role="doc-endnotes"><ol>…</ol></div>
// (unlike goldmark's default, the oracle has no <hr> inside).
func renderFootnoteList(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if entering {
		_, _ = w.WriteString(`<div class="footnotes" role="doc-endnotes">\n<ol>\n`)
	} else {
		_, _ = w.WriteString(`</ol>\n</div>\n`)
	}
	return ast.WalkContinue, nil
}
