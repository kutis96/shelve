// Package pipeline orchestrates a full site build.
//
// Stages (docs/architecture.md §Pipeline). Per-document order follows
// Jekyll: Liquid runs BEFORE markdown (so {% link %} works inside markdown
// link targets), and the excerpt is split in raw markdown, then each half
// is Liquid-rendered and markdown-converted separately.
//
//  1. load config                        (internal/config)
//  2. discover documents + static assets
//  3. parse front matter                 (internal/frontmatter)
//  4. resolve URLs / permalinks          (internal/site)
//  5. build data model: site, prev/next (internal/site)
//  6. per document: split raw excerpt → Liquid (body, excerpt) →
//     layout + includes (Liquid) → markdown over the whole (internal/markdown)
//  7. paginate paginated pages           (jekyll-paginate semantics)
//  8. copy static assets byte-for-byte   (honouring exclude)
//  9. write the output tree (+ remove stale files)
package pipeline

import "errors"

// Build renders the site rooted at source into outDir.
//
// Not implemented yet — see docs/architecture.md §Milestones (M1).
func Build(source, outDir string) error {
	return errors.New("pipeline.Build: not implemented yet (scaffold)")
}
