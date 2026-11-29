package markdown

import (
	"strings"
	"testing"
)

// These tests assert the ORACLE markup (Jekyll/kramdown output on the real
// site, verified 2026-11-28 — see docs/jelly-surface.md §Markdown). The
// expected fragments were copied from the oracle HTML, not invented.

func render(t *testing.T, src string) string {
	t.Helper()
	out, err := Render(src)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	return out
}

func TestImageAttributeSyntax(t *testing.T) {
	out := render(t, "![A screenshot of Bitforge v0.32.0](/img/bitforge/bitforge-screen.png){:.dithered-inverted}\n")
	want := `<img src="/img/bitforge/bitforge-screen.png" alt="A screenshot of Bitforge v0.32.0" class="dithered-inverted" />`
	if !strings.Contains(out, want) {
		t.Errorf("output = %q\nwant to contain %q", out, want)
	}
}

func TestTaskLists(t *testing.T) {
	out := render(t, "- [ ] BDF import/export is still marginal\n- [x] Implemented and published\n")
	for _, want := range []string{
		`<li class="task-list-item"><input type="checkbox" class="task-list-item-checkbox" disabled="disabled" /> BDF import/export is still marginal</li>`,
		`<li class="task-list-item"><input type="checkbox" class="task-list-item-checkbox" disabled="disabled" checked="checked" /> Implemented and published</li>`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output = %q\nwant to contain %q", out, want)
		}
	}
}

func TestFootnotes(t *testing.T) {
	out := render(t, "Enjoy the convenience of representing time within a day![^1]\n\n[^1]: Let's pretend things like leap days don't exist.\n")
	for _, want := range []string{
		`<sup id="fnref:1" role="doc-noteref"><a href="#fn:1" class="footnote" rel="footnote">1</a></sup>`,
		`<div class="footnotes" role="doc-endnotes">`,
		`<li id="fn:1" role="doc-endnote">`,
		`class="reversefootnote" role="doc-backlink"`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output = %q\nwant to contain %q", out, want)
		}
	}
	if strings.Contains(out, "<hr") {
		t.Errorf("oracle has no <hr> inside the footnotes block, got: %q", out)
	}
}

func TestStrikethrough(t *testing.T) {
	out := render(t, "keep ~~old note~~ going\n")
	if !strings.Contains(out, "<del>old note</del>") {
		t.Errorf("output = %q, want <del>old note</del>", out)
	}
}

func TestHeadingAutoID(t *testing.T) {
	out := render(t, "## Unfinished Bits\n\ntext\n")
	if !strings.Contains(out, `<h2 id="unfinished-bits">Unfinished Bits</h2>`) {
		t.Errorf("output = %q, want <h2 id=\"unfinished-bits\">", out)
	}
}

func TestCodeBlocks(t *testing.T) {
	fencedLang := render(t, "```json5\n{\"a\":1}\n```\n")
	if !strings.Contains(fencedLang, `<code class="language-json5">`) {
		t.Errorf("fenced lang: %q, want class=\"language-json5\"", fencedLang)
	}

	fencedPlain := render(t, "```\nplain code\n```\n")
	if !strings.Contains(fencedPlain, `class="language-plaintext highlighter-rouge"`) {
		t.Errorf("fenced plain: %q, want highlighter-rouge class", fencedPlain)
	}

	indented := render(t, "text\n\n    indented code line\n\nmore\n")
	if !strings.Contains(indented, `class="language-plaintext highlighter-rouge"`) {
		t.Errorf("indented: %q, want highlighter-rouge class", indented)
	}
}

func TestHTMLCommentSurvives(t *testing.T) {
	// Oracle fact: the excerpt separator comment remains in the final HTML.
	out := render(t, "para one\n\n<!--more-->\n\npara two\n")
	if !strings.Contains(out, "<!--more-->") {
		t.Errorf("output = %q, want the comment preserved", out)
	}
}

func TestNonBreakingSpace(t *testing.T) {
	// Oracle fact: &nbsp; becomes the U+00A0 character (bytes C2 A0).
	out := render(t, "R.&nbsp;K. (aka&nbsp;X)\n")
	if !strings.Contains(out, "\u00a0") {
		t.Errorf("output = %q, want U+00A0 (\\u00a0) for &nbsp;", out)
	}
}

func TestEntityPreserved(t *testing.T) {
	out := render(t, "File-Based Navigation Metaphor&lt;TM&gt;\n")
	if !strings.Contains(out, "&lt;TM&gt;") {
		t.Errorf("output = %q, want &lt;TM&gt; preserved", out)
	}
}

func TestInlineHTMLPassThrough(t *testing.T) {
	out := render(t, "CO<sub>2</sub> concentration\n")
	if !strings.Contains(out, "<sub>2</sub>") {
		t.Errorf("output = %q, want <sub>2</sub> pass-through", out)
	}
}
