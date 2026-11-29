// Package liquid implements the small Liquid subset used by
// oneday.comesfrom.space. The supported set is closed and enumerated in
// docs/jelly-surface.md §Liquid; it grows only when the site needs it.
//
// Supported:
//   - tags: if/else/endif, unless/endunless, for/in/endfor, assign, include, link
//   - filters: escape, strip_html, strip_newlines, truncate, prepend, replace, date, sort, uniq
//   - variables: dotted lookups (site.title, page.url, post.date, paginator.posts)
//   - semantics: nil handling, truthiness, `or` in conditions, string/number ==
package liquid

import (
	"fmt"
	"os"
	"path/filepath"
)

// Options configures an Engine.
type Options struct {
	// IncludesDir is the directory containing include files
	// (the site's _includes directory). Required for {% include %}.
	IncludesDir string

	// LinkResolver resolves a {% link %} source path to its output URL.
	// Required when templates use {% link %}; errors should name the path.
	LinkResolver func(path string) (string, error)
}

// Engine renders templates against data-model scopes.
type Engine struct {
	opts Options
}

// New returns a ready-to-use engine.
func New(opts Options) *Engine { return &Engine{opts: opts} }

// Render renders template with the given root scope (keys like "site",
// "page", "post", "paginator").
func (e *Engine) Render(template string, root map[string]any) (string, error) {
	toks, err := lex(template)
	if err != nil {
		return "", err
	}
	body, err := parse(toks)
	if err != nil {
		return "", err
	}
	ev := &evaluator{e: e, sc: &scope{vars: root}}
	return ev.renderBody(body)
}

// renderInclude renders an include file with the current scope.
func (e *Engine) renderInclude(file string, sc *scope) (string, error) {
	if e.opts.IncludesDir == "" {
		return "", fmt.Errorf("include %q: no includes directory configured", file)
	}
	path := filepath.Join(e.opts.IncludesDir, file)
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("include %q: %w", file, err)
	}
	toks, err := lex(string(data))
	if err != nil {
		return "", fmt.Errorf("include %q: %w", file, err)
	}
	body, err := parse(toks)
	if err != nil {
		return "", fmt.Errorf("include %q: %w", file, err)
	}
	ev := &evaluator{e: e, sc: sc}
	out, err := ev.renderBody(body)
	if err != nil {
		return "", fmt.Errorf("include %q: %w", file, err)
	}
	return out, nil
}

// resolveLink resolves a {% link %} path via the configured resolver.
func (e *Engine) resolveLink(path string) (string, error) {
	if e.opts.LinkResolver == nil {
		return "", fmt.Errorf("link %q: no link resolver configured", path)
	}
	url, err := e.opts.LinkResolver(path)
	if err != nil {
		return "", fmt.Errorf("link %q: %w", path, err)
	}
	return url, nil
}
