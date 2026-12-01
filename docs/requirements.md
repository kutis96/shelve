# Requirements

Shelve is a static site generator in Go with exactly one job: **build
[oneday.comesfrom.space](https://oneday.comesfrom.space) from its existing
Jekyll sources**, and serve it with live rebuilds. It is deliberately not a
general-purpose Jekyll replacement. The supported subset of Jekyll is defined
by what this site actually uses, and grows only when the site (or an explicit
request) needs more.

The reference site's source lives in the sibling repository
`../oneday.comesfrom.space`. Treat it as read-only input.

## Non-negotiable acceptance criteria

1. `shelve build ../oneday.comesfrom.space -o out` produces an output tree
   that is semantically equivalent to `bundle exec jekyll build`'s `_site`.
   The Jekyll build is the **oracle** (see §Verification).
2. `shelve serve` serves that tree and rebuilds within a second of a source
   change, reloading the browser.
3. Both commands run unchanged on GitHub Actions `ubuntu-latest` and on
   macOS (arm64). The binary must be static (`CGO_ENABLED=0`) — the GitHub
   Pages deploy job runs it on a Linux host (FR-14).

## Functional requirements

### FR-1 · CLI
- `shelve build [source-dir] [-o out-dir]` (defaults: `.` and `_site`)
- `shelve serve [source-dir] [-a addr]` (default addr `:4000`)
- `shelve version`
- Non-zero exit and a message naming the offending file (when known) on any
  build error.

### FR-2 · Config
Parse `_config.yml`. Keys in use on this site:

| key | value here | notes |
|---|---|---|
| `title`, `email`, `author`, `description` | — | exposed as `site.*` |
| `baseurl`, `url` | `""` | used via `prepend: site.baseurl`; must work when empty |
| `github_username` | `kutis96` | informational on this site |
| `timezone` | `Europe/Prague` | best effort (FR-11) |
| `excerpt_separator` | `<!--more-->` | FR-7 |
| `paginate` | `16` | FR-9 (page size for all collections) |
| `exclude` | `[README.md]` | FR-13 |
| `plugins` | `jekyll-feed`, `jekyll-paginate` | only the paginate behaviour is implemented; **jekyll-feed is explicitly out of scope** (owner decision, 2026-11-28) |

Unknown keys must be tolerated. Unknown plugins must not fail the build
(warn at most).

### FR-3 · Front matter
YAML between leading `---` fences. Fields in use: `layout`, `title`,
`date` (or derived from the post filename), `categories`, `tags`,
`permalink` (404.html only). Every front-matter field must be reachable as
`page.<key>` / `post.<key>` in templates — e.g. `page.meta` is referenced by
`_includes/post-meta.html` and currently resolves to nil for all documents
(nil handling must be correct).

### FR-4 · Content discovery
- **Posts**: `_posts/YYYY-MM-DD-slug.md`; date parsed from the filename;
  `site.posts` sorted newest-first.
- **Pages**: every other `.md`/`.html` document outside underscore
  directories (including `index.md` → root index and `404.html`).
- **Layouts** `_layouts/*.html`; **includes** `_includes/*.html`
  (parameterless `{% include %}` only).
- **Static assets**: everything else that is not excluded → copied
  byte-for-byte (css/, js/, img/, shader/, CNAME, favicon.ico).

### FR-5 · Permalinks
- **Posts**: `/:categories/:year/:month/:day/:basename.html` where
  - `:categories` = front-matter categories joined by `/` (`project` for
    most posts, `docs` for the ESP-thermal post),
  - `:year/:month/:day` = the three **separate path segments** of the
    filename date,
  - `:basename` = the filename minus its date prefix and extension.
    **It is the filename, not the slugified title** — verified against the
    oracle: the bitforge post's title is "Bitforge, a web-based bitmap font
    editor" but its URL basename is `bitforge`; the ESP post's title is
    "Dev-Lab's ESP Thermal Camera Streamer" but its URL basename is
    `esp-thermal-camera`.
- **Pages**: path-preserving, `.md` → `.html` (e.g. `projects/list.md` →
  `projects/list.html`); `index.md` → `index.html`.
- Explicit `permalink:` front matter overrides (used by 404.html).

> ⚠️ **Separator warning.** In post URLs, year, month and day are three
> separate path segments — the pattern above shows each as its own
> `/:segment/` component. A model working on this repo has repeatedly
> "remembered" these URLs with the wrong separators, even when shown the
> correct output; byte-level evidence is in
> `docs/experiments/url-separators/`. **Never hand-write concrete post
> URLs.** Generate them from the oracle (`find _site …`) and verify with
> `scripts/verify-urls.sh` (`make check`).

### FR-6 · Markdown rendering
kramdown (Jekyll's default) subset as used by this site. The oracle HTML is
ground truth. Confirmed rendering facts (verified against the oracle,
2026-11-28):

| construct in source | oracle output |
|---|---|
| `![alt](src){:.dithered-inverted}` (standalone line) | `<p><img src="src" alt="alt" class="dithered-inverted" /></p>` — kramdown wraps standalone images in a paragraph |
| `~~text~~` | `<del>text</del>` |
| fenced code with language (```json5) | oracle: Rouge-wrapped; **shelve deviates by owner decision 2026-11-30**: plain `<pre><code class="language-json5">…</code></pre>` |
| indented code block | oracle: Rouge-wrapped `highlighter-rouge`; **shelve deviates (same decision)**: plain `<pre><code>…</code></pre>` — diffcheck compares code blocks by content only |
| `- [ ]` / `- [x]` | `<li class="task-list-item"><input type="checkbox" class="task-list-item-checkbox" disabled="disabled" [checked="checked"] />…</li>` — 236 such items in the projects list page alone |
| `[^1]` + `[^1]: text` | `<sup id="fnref:1" role="doc-noteref"><a href="#fn:1" class="footnote" rel="footnote">1</a></sup>` and a `<div class="footnotes" role="doc-endnotes">` containing `<li id="fn:1" role="doc-endnote">…` |
| markdown headings | auto-IDs per kramdown (e.g. `<h2 id="unfinished-bits">`); layout-supplied headings are raw HTML and stay id-less |
| `---` | `<hr />` |
| inline HTML (`<style>`, `<script>`, `<sub>`, `<br>`) | passed through |
| `&ndash;`, `&lt;`, `&gt;` | preserved as typed |
| `&nbsp;` | normalized in output (verify exact byte against the oracle) |
| nested lists (4+ levels), blockquotes | standard markup |

Anything not listed here is "match the oracle", and gets listed here (with
the verified markup) once implemented.

### FR-7 · Excerpts
Split the **raw markdown** on `excerpt_separator` *before* rendering; render
both halves. `post.excerpt` / `page.excerpt` = the rendered before-half.
The projects index compares `post.excerpt == post.content` (string equality
on rendered HTML) to choose EXCERPT vs CONTENT display — that comparison
must behave exactly like Jekyll's.

### FR-8 · Liquid subset
Closed, enumerated set — full inventory with file-level examples in
`docs/jelly-surface.md §Liquid`:
- **tags**: `if/else/endif`, `unless/endunless`, `for/in/endfor`, `assign`,
  `include`, `link`
- **filters**: `escape`, `strip_html`, `strip_newlines`, `truncate`,
  `prepend`, `replace`, `date`, `sort`, `uniq`
- **variables**: `site.*`, `page.*`, `post.*`, `paginator.*`
- **semantics**: nil handling, truthiness, `or` in conditions, string `==`

Anything not in the inventory is out of scope until the site needs it.

### FR-9 · Pagination (collections)
Posts declare membership via the front-matter list `collections:`; a
collection exists when it is claimed by ≥1 post AND an index document lives
at `/<name>/`. The name maps to URLs by convention — `projects` →
`/projects/:num/`, nested names allowed (`tags/arduino` →
`/tags/arduino/:num/`). A post may claim several collections.
- `paginate` (16) is the page size for all collections; 0 or absent disables
  pagination entirely;
- page 1 at the base path (`/<name>/`); pages N ≥ 2 at `/<name>/N/`; a
  multi-page collection ALSO emits page 1 at its `/1/` alias so the uniform
  `/N/` prev/next links all resolve (single-page collections emit no alias —
  byte-identical to before);
- a claim with no index document is a build warning on stderr; the post still
  renders normally. An index document with no claiming posts is just a static
  page;
- variables: `paginator.posts`, `.page`, `.per_page`, `.total_pages`,
  `.total_posts`, `.previous_page`, `.next_page`, `.previous_page_path`,
  `.next_page_path` (neighbour paths as full URL paths), scoped per
  collection.
The regression fixture pins the edges: one claim with no index document
(`tags/image`) exercises the warning path, and a post claiming two
collections (`projects` + `tags/fpga`) exercises multi-membership.

### FR-10 · Template data model
- `site`: `time`, `pages` (non-post documents), `posts` (newest first), and
  every config key (FR-2).
- `page`: `url`, `title`, `date`, `excerpt`, `content`, `layout`,
  `permalink`, `previous`, `next` (posts: neighbours in `site.posts`
  order), plus any front-matter field.
- `post`: same surface; `date` from the filename; `categories`, `tags`.

### FR-11 · Timezone
`site.time` uses the configured `timezone` when the host provides it
(GitHub runners do); otherwise host-local. Impact on this site: the footer
year only. Low priority — a wrong year is a visible but harmless bug.

### FR-12 · Serve mode
- HTTP server, default `:4000`, serving the built tree; unknown paths →
  the 404 document.
- Watch the source tree (fsnotify: kqueue on macOS, inotify on Linux),
  debounce ~150 ms, rebuild on change.
- Live reload: inject a tiny client script that reloads the page after a
  rebuild.

### FR-13 · Static assets & exclude
Copy non-processed files byte-for-byte, preserving structure; honour
`exclude` (today: README.md) and the implicit underscore-directory rule.

### FR-14 · Deploy to GitHub Pages
- `shelve build -o <dir>` must produce a Pages-ready tree.
- Must run on GitHub Actions `ubuntu-latest` (free tier): static binary
  (`CGO_ENABLED=0`), no runtime dependencies, no non-Go tooling.
- Workflow (lives in the **oneday** repo, not here —
  `.github/workflows/deploy.yml`, added 2026-11-30): checkout → setup-go →
  `go run github.com/kutis96/shelve/cmd/shelve@<tag> build . -o _site` →
  configure-pages → upload-pages-artifact → deploy-pages. Pin shelve by tag
  (currently v0.1.1). shelve is a **public** Go module, so `go run …@<tag>` simply fetches it from the
  public module proxy — no auth or secrets needed. Output goes to `_site` — the site's existing Pages
  artifact dir — not a new one.

## Non-functional requirements

- **NFR-1** Go ≥ 1.26; stdlib first. Allowed dependencies: goldmark
  (markdown), fsnotify (watch). YAML is hand-rolled for the closed subset
  (`internal/yamlite`, see `docs/jelly-surface.md §YAML`) — deliberately not a
  library dependency. Any other dependency needs a justification in the commit
  message.
- **NFR-2** Deterministic output: stable ordering everywhere; identical
  inputs ⇒ identical bytes (except `site.time`), so oracle diffs are clean.
- **NFR-3** Full build of this site < 1 s — it is tiny; slowness is a bug.
- **NFR-4** First-class platforms: Linux x86-64 (incl. GH Actions) and
  macOS (arm64 + amd64). Windows best-effort (CI cross-compile check only).
- **NFR-5** Errors are actionable: name the file (and the template position
  when known). No silent skipping of broken documents.
- **NFR-6** No global state; packages are small and single-purpose (see
  `docs/architecture.md`).

## Out of scope (for now)

- **jekyll-feed / RSS** — dropped by owner decision 2026-11-28 (unused,
  never referenced from the site). The `plugins:` entry must simply be
  ignored. Revisit only on request.
- Collections, `_data` files, `where` / `case` / `capture` / `raw` /
  `cycle`, `forloop` special variables, Sass, i18n, reading time, other
  plugins.
- Building sites other than oneday.comesfrom.space.

## Verification

- **Oracle**: `bundle exec jekyll build` in `../oneday.comesfrom.space`
  (`make oracle`). Its `_site/` is ground truth. Rebuild it whenever the
  site source changes.
- **Semantic diff** (`scripts/diffcheck.py`, `make diffcheck`): file-set
  equality (modulo `feed.xml`, which shelve intentionally does not emit),
  then per-file HTML comparison after entity/whitespace normalization —
  tag structure, attributes, text content. Code blocks compare by CONTENT
  only (owner-approved no-Rouge deviation). Binary assets byte-compare.
  First divergence reported with context.
- **URL hygiene**: `scripts/verify-urls.sh` (`make check`) verifies every
  concrete path documented in this repo against the oracle. Exists because
  of `docs/experiments/url-separators/`.
- **Browser spot-check** of `shelve serve` output before shipping any
  milestone.
