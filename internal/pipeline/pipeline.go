// Package pipeline orchestrates a full site build.
//
// Stages (docs/architecture.md §Pipeline):
//
//  1. load config                        (internal/config)
//  2. discover documents + static assets
//  3. parse front matter
//  4. render markdown + split excerpts   (internal/markdown)
//     — split on excerpt_separator BEFORE rendering; render both halves
//  5. resolve URLs / permalinks
//  6. build data model: site, prev/next (internal/site)
//  7. apply layout + includes, render Liquid (internal/liquid)
//  8. paginate paginated pages           (jekyll-paginate semantics)
//  9. copy static assets byte-for-byte   (honouring exclude)
// 10. write the output tree
package pipeline

import "errors"

// Build renders the site rooted at source into outDir.
//
// Not implemented yet — see docs/architecture.md §Milestones (M1).
func Build(source, outDir string) error {
	return errors.New("pipeline.Build: not implemented yet (scaffold)")
}
