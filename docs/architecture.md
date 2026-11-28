# Architecture

## Pipeline

```
_config.yml ──► config                      (internal/config)
discovery   ──► documents (posts/pages) + static assets
front matter ─► Doc.Data                    (internal/frontmatter)
permalinks  ──► Doc.URL                     (internal/site)
data model  ──► Site{Time, Pages, Posts} + prev/next
per document:
  excerpts  ──► raw body split on excerpt_separator (both halves kept RAW)
  liquid    ──► Liquid over raw body, then over raw excerpt   (internal/liquid)
  layout    ──► layout + includes applied, Liquid again (content = raw body)
  markdown  ──► goldmark over the WHOLE result → Doc.Content   (internal/markdown)
                goldmark over the excerpt  → Doc.Excerpt
pagination  ──► one output per page-number of paginated pages
static copy ──► assets, byte-for-byte, minus exclude
write       ──► outDir                      (internal/pipeline)
```

Ordering matters and follows Jekyll: **Liquid runs before markdown**
(that is why `{% link %}` works inside markdown link targets); the excerpt
is split on the separator in RAW markdown, then each half is Liquid-
rendered and markdown-converted separately; URLs resolve before Liquid
(templates read `page.url`); pagination slices the post list before Liquid
runs for paginated pages. Template variables `post.excerpt` / `page.excerpt`
are the FINAL rendered HTML (FR-7).

## Packages

| package | responsibility | status (M0) |
|---|---|---|
| `cmd/shelve` | CLI dispatch (build / serve / version) | done (skeleton) |
| `internal/config` | `_config.yml` → typed config + raw map | M1 |
| `internal/frontmatter` | YAML front matter split + parse | M1 |
| `internal/site` | data model: `Site`, `Doc`, `Paginator` + URL resolution | M1 |
| `internal/markdown` | kramdown-subset rendering | stub |
| `internal/liquid` | the closed Liquid subset | stub |
| `internal/pipeline` | build orchestration | stub |
| `internal/server` | serve + live reload | stub |
| `internal/watch` | debounced fsnotify wrapper | doc only |

## Key decisions

- **Markdown**: goldmark (CommonMark + GFM) as the base engine, with
  targeted node renderers/decorators for the kramdown-specific facts in
  FR-6 (image attributes, task-list classes, footnotes, heading IDs,
  `<del>`, code-block classes). Rationale: one well-maintained CommonMark
  engine plus small, individually testable deltas — rather than porting
  kramdown.
- **Liquid**: hand-rolled for the closed subset (lexer + parser +
  evaluator, estimated 1–2 kLOC) — **or** adopt an existing Go Liquid
  library if it matches the oracle on *every* construct in
  `docs/jelly-surface.md`. Decision gate: M2. Criterion: every example in
  the inventory passes the oracle diff; anything it gets wrong, we
  implement ourselves.
- **Watching**: fsnotify (pure Go; kqueue on macOS, inotify on Linux),
  ~150 ms debounce, rebuild-on-settle.
- **Serve**: build to disk (the out dir), `http.FileServer` over it, plus
  a live-reload script injected into HTML responses. Serving from disk
  keeps `shelve build` and `shelve serve` on the exact same code path.
- **Determinism**: all collections sorted before any template iteration
  (posts by date desc, then path; pages by path); no map-order leakage
  into output (NFR-2).

## Milestones

- **M0** scaffold (this commit): repo, docs, CLI skeleton, data-model
  types, CI, verify-urls.
- **M1** build skeleton: config, front matter, discovery, static copy,
  goldmark base rendering, output writing; `scripts/diffcheck.sh` v1
  (file-set + semantic diff). *Gate: diffcheck reports only the known
  kramdown-delta mismatches* (task-list classes, footnotes, image attrs,
  heading IDs, `<del>`, code classes).
- **M2** Liquid subset + data model + permalinks. *Gate: oracle diff
  clean for all non-paginated pages.*
- **M3** pagination (jekyll-paginate semantics). *Gate: oracle diff fully
  clean (modulo `feed.xml`), including the 8-posts-1-page edge case.*
- **M4** serve / watch / live-reload. *Gate: manual browser pass on both
  macOS and (via CI artifacts) Linux.*
- **M5** parity + deploy: release tag; oneday-repo GitHub Actions workflow
  (FR-14); `go run …@<tag>` pinned.

## Testing

- Table-driven unit tests per package; oracle-derived fixtures in
  `testdata/` (copied from the site repo, committed, not edited).
- `scripts/verify-urls.sh` in CI: documented paths must exist in the
  oracle.
- No network access in tests.
- CI matrix: ubuntu-latest + macos-latest, `CGO_ENABLED=0` throughout,
  plus linux/windows cross-compile checks.
