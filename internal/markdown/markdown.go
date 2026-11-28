// Package markdown renders the kramdown/GFM subset used by
// oneday.comesfrom.space into HTML.
//
// The oracle (Jekyll's own output — `make oracle`) is the ground truth for
// expected markup. Confirmed rendering facts live in
// docs/jelly-surface.md §Markdown; anything not listed there is "match the
// oracle" and gets listed there once implemented.
package markdown

import "errors"

// Render converts a raw markdown body into HTML.
//
// Not implemented yet. Planned shape: goldmark (CommonMark + GFM
// extensions) as the base engine, with targeted node renderers for the
// kramdown-specific facts in use: image attribute syntax ({:.class}), GFM
// task-list classes, footnotes (fnref:N / fn:N), heading auto-IDs, <del>
// strikethrough, and the code-block classes (language-*,
// language-plaintext highlighter-rouge).
func Render(raw string) (string, error) {
	return "", errors.New("markdown.Render: not implemented yet (scaffold)")
}
