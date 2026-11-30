# Architecture

## Pipeline

```
_config.yml ──► config                      (internal/config)
discovery   ──► documents (posts/pages) + static assets
front matter ─► Doc.Data                    (internal/frontmatter)
permalinks  ──► Doc.URL                     (internal/site)
data model  ──► Site{Time, Pages, Posts} + prev/next
per document:
  excerpts  ──► posts: raw body split on excerpt_separator (part before it);
                pages: front-matter `excerpt` field or empty — no splitting
  liquid    ──► Liquid over the raw body, then over the raw excerpt
  markdown  ──► goldmark over each (internal/markdown) — .md docs ONLY;
                .html/.htm docs are Liquid-only (Jekyll converts by extension)
  layout    ──► layout chain innermost→outermost, Liquid only, content =
                rendered body; the oracle keeps layout HTML byte-exact,
                so it is never re-run through markdown
pagination  ──► one output per page-number of paginated pages
static copy ──► assets, byte-for-byte, minus exclude
write       ──► outDir                      (internal/pipeline)
```

Ordering matters and follows Jekyll: **Liquid runs before markdown**
(that is why `{% link %}` works inside markdown link targets); the excerpt
is split on the separator in RAW markdown, then each half is Liquid-
rendered and markdown-converted separately; URLs resolve after dates exist
(post permalinks embed the date) but before any Liquid runs (templates read
`page.url`); pagination slices the post list before Liquid runs for paginated
pages. Template variables `post.excerpt` / `page.excerpt` are the FINAL
rendered HTML (FR-7).

Post order: date descending, tie-break path DESCENDING in our newest-first
array — i.e. Jekyll's ascending `date, then path` (`document.rb#<=>`) with
both keys reversed; for equal dates the earlier filename is OLDER.

## Packages

| package | responsibility | status (2026-11-30) |
|---|---|---|
| `cmd/shelve` | CLI dispatch (build / serve / version) | build done; serve stub |
| `internal/config` | `_config.yml` → typed config + raw map | done (M1a) |
| `internal/frontmatter` | YAML front matter split + parse | done (M1a) |
| `internal/site` | data model: URLs, permalinks | done (M1a) |
| `internal/markdown` | kramdown-subset rendering (goldmark + deltas) | done (M1b/M3) |
| `internal/liquid` | the closed Liquid subset | done (M2) |
| `internal/pipeline` | build orchestration, pagination, stale cleanup | done (M3) |
| `internal/server` | serve + live reload | stub (M4) |
| `internal/watch` | debounced fsnotify wrapper | doc only (M4) |

## Key decisions

- **Markdown**: goldmark (CommonMark + Strikethrough + TaskList +
  Footnote; deliberately NOT the GFM bundle — Linkify would autolink bare
  URLs and Tables are unused) as the base engine, with targeted node
  renderers/preprocessing for the kramdown-specific facts in FR-6 (smart
  quotes, ellipsis, task-list class accumulation, standalone-image
  paragraphs, mailto text, footnotes, heading IDs, `<del>`, void
  self-closing). Code blocks are plain `<pre><code>` — owner decision
  2026-11-30, no Rouge. Rationale: one well-maintained CommonMark engine
  plus small, individually testable deltas — rather than porting kramdown.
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
  types, CI, verify-urls. ✅
- **M1** build skeleton: config, front matter, discovery, static copy,
  goldmark base rendering, output writing; `scripts/diffcheck.py`
  (file-set + semantic diff). ✅ (2026-11-30)
- **M2** Liquid subset + data model + permalinks. *Gate: oracle diff
  clean for all non-paginated pages.* ✅ (2026-11-30)
- **M3** pagination (jekyll-paginate semantics). *Gate: oracle diff fully
  clean (modulo `feed.xml`), including the posts-per-page edge case.*
  ✅ (2026-11-30 — `make diffcheck`: 67 ok, 0 diff; feed.xml intentionally
  absent per owner decision)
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
