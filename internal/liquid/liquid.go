// Package liquid implements the small Liquid subset used by
// oneday.comesfrom.space. The supported set is closed and enumerated in
// docs/jelly-surface.md §Liquid; it grows only when the site needs it.
//
// Hand-rolled (parser + evaluator over the enumerated tags, filters, and
// variable surface) unless the M2 decision gate in docs/architecture.md
// adopts an existing Go Liquid library — in which case this package becomes
// the thin adapter around it.
package liquid

import "errors"

// Engine renders templates against a data model
// (site / page / post / paginator).
type Engine struct{}

// New returns a ready-to-use engine.
func New() *Engine { return &Engine{} }

// Render renders template with the given root scope.
//
// Not implemented yet — see docs/architecture.md §Milestones (M2).
func (e *Engine) Render(template string, scope map[string]any) (string, error) {
	return "", errors.New("liquid.Engine.Render: not implemented yet (scaffold)")
}
