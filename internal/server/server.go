// Package server implements `shelve serve`: HTTP serving of the built site
// plus a file watcher that triggers rebuilds (FR-12).
//
// Design: build to disk (the out dir), serve that directory with
// http.FileServer, and inject a small live-reload script into HTML
// responses. Serving from disk keeps `shelve build` and `shelve serve` on
// the exact same code path.
package server

import "errors"

// Serve builds the site once, serves it on addr (e.g. ":4000"), and
// rebuilds on source changes (fsnotify + ~150 ms debounce).
//
// Not implemented yet — see docs/architecture.md §Milestones (M4).
func Serve(source, outDir, addr string) error {
	return errors.New("server.Serve: not implemented yet (scaffold)")
}
