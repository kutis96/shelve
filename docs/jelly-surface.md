# The Jekyll surface shelve must support

This is the closed inventory of everything oneday.comesfrom.space uses from
Jekyll. Shelve implements exactly this — and only grows when the site
grows. **When the site adds a new tag, filter, construct, or plugin
behaviour, update this file first**: it is the contract, and the oracle
diff + `scripts/verify-urls.sh` are the tests.

Inventory date: 2026-11-30 (site state re-checked). Site state: 9 posts, 3 layouts, 6 includes,
plugins `jekyll-paginate` + `jekyll-feed`[1].

[1] jekyll-feed is in the site's Gemfile but is **explicitly out of scope**
for shelve (owner decision 2026-11-28: unused, never referenced from the
site). Shelve ignores the entry.

## Config

See requirements FR-2 for the key table. Note: `baseurl` and `url` are
empty strings on this site — `prepend: site.baseurl` must still produce the
correct (unchanged) path.

## YAML subset (hand-rolled `internal/yamlite`)

Shelve does not depend on a general-purpose YAML library. `_config.yml` and
every document front-matter block are parsed by `internal/yamlite`, a small
line-based parser for the **closed subset** below — the same discipline as the
Liquid engine (rule 2). A construct outside the subset fails loudly, naming
the line (rule 7), so a growing site gets an explicit error instead of a silent
misparse.

Verified inventory (2026-11-30; `_config.yml` + all 21 front-matter blocks):

| construct | where | example (verbatim) |
|---|---|---|
| `key: plain-scalar` | config, all front matter | `title: ONEDAY.COMESFROM.SPACE`, `permalink: /404.html` |
| integer scalar | `_config.yml` only | `paginate: 16` (the site's sole int) |
| double-quoted string (+ optional inline comment) | config, post titles | `baseurl: "" # the subpath…` |
| `- scalar` list under a bare key | front matter (`categories`, `tags`, `collections`) | `  - implemented`; `  - projects` |
| folded block scalar `>-` (header may carry an inline comment) | `_config.yml` description | `description: >- # this means to ignore newlines until "baseurl:"` |
| full-line comments, blank lines | everywhere | `# Site settings` |

Value types produced: `string`, `int`, `bool`, `nil`, or `[]any` of scalars.
Double-quoted strings honour the escapes `\" \\ \n \t \r`; single-quoted use
the `''` escape; booleans accept YAML 1.1's `true/false/yes/no/on/off`. (The
site uses none of single-quotes, booleans, or nulls today — supported for cheap
completeness.)

**Not supported (loud error, line-numbered):** nested mappings, nested lists,
anchors/aliases (`&`/`*`), flow syntax (`{…}`, `[…]`), multi-document streams,
tabs in indentation. If the site ever needs one of these, extend this table
first (rule 2) and grow `internal/yamlite`.

The parser is pinned by golden tests: `internal/yamlite/testdata/*.yml` are the
real blocks extracted from the oracle site; each `.json` records what the
reference parser (`go.yaml.in/yaml/v3`) produced before it was removed. To add a
new block to the set after the site's YAML grows, extract its fenced content to
a `.yml`, record any maintained YAML 1.1 implementation's output as the `.json`,
and confirm `go test ./internal/yamlite/` still passes.

## Liquid tags

| tag | used in | example (verbatim from source) |
|---|---|---|
| `if / else / endif` | head.html, sidebar.html, post-meta.html, post-nav.html, projects/index.html | `{% if page.title %}…{% else %}…{% endif %}` |
| `unless / endunless` | projects/index.html | `{% unless paginator.previous_page or paginator.next_page %}` |
| `for / in / endfor` | sidebar.html, projects/index.html | `{% for my_page in my_pages %}` |
| `assign` | sidebar.html | `{% assign my_pages = site.pages \| sort:"title" \| uniq:"title" %}` |
| `include` | layouts, projects/index.html | `{% include sidebar.html %}` — always parameterless |
| `link` | all posts, projects/list.md | `{% link _posts/2023-05-06-icedip.md %}` → the post's output URL; also used with page paths like `{% link dectime.md %}` |

Notes:
- `if` conditions use `==` and `or` (e.g. `paginator.previous_page or
  paginator.next_page`); comparisons are string/nil based.
- `page.meta` is referenced (post-meta.html) but defined by no document —
  nil handling must be correct.
- `post.excerpt == post.content` (projects/index.html) is string
  comparison of two rendered-HTML values (FR-7).

## Liquid filters

| filter | usage | example |
|---|---|---|
| `escape` | `x \| escape` | `{{ page.title \| escape }}` |
| `strip_html` | `x \| strip_html` | `{{ page.excerpt \| strip_html \| strip_newlines \| truncate: 160 }}` |
| `strip_newlines` | `x \| strip_newlines` | (chained above) |
| `truncate` | `x \| truncate: 160` | (chained above) — default ellipsis `…` |
| `prepend` | `x \| prepend: y` | `{{ my_page.url \| prepend: site.baseurl }}` |
| `replace` | `x \| replace: a, b` | `{{ page.url \| replace: 'index.html', '' \| prepend: site.baseurl }}` |
| `date` | `x \| date: "fmt"` | `{{ page.date \| date: "%b %d, %Y" }}`, `{{ site.time \| date: '%Y' }}` |
| `sort` | `arr \| sort: "prop"` | `site.pages \| sort: "title"` |
| `uniq` | `arr \| uniq: "prop"` | chained after `sort` |

`date`: implement a Ruby→Go format mapping over the common token set
(`%Y %m %d %b %B %H %M %S` and friends); the only formats on this site
today are `"%b %d, %Y"` and `"%Y"`.

## Template variables

- `site`: `title email author description baseurl url github_username
  time pages posts paginate`
- post front matter may carry `collections:` (list of collection names, FR-9)
- `page`: `url title date excerpt content layout permalink previous next`
  + any front-matter field (e.g. `meta`)
- `post`: `url title date excerpt content categories tags previous next`
- `paginator`: `posts page total_pages total_posts previous_page
  next_page previous_page_path next_page_path`

## Markdown constructs

See requirements FR-6 for the confirmed oracle markup. In use: headings
h1–h4; bold/italic; `~~strikethrough~~`; links (inline, and inside `{%
link %}` targets); images with `{:.class}` attribute syntax; fenced code
with language (json5, c, plain); indented code; nested lists 4+ levels deep;
GFM task lists `- [ ]` / `- [x]`; blockquotes (including empty `>`
continuation lines); `---` horizontal rules; footnotes (`[^1]`, one on the
site today); inline HTML (`<style>`, `<script>`, `<sub>`, `<br>`, HTML
entities).

### Oracle-verified rendering facts (kramdown 2.4.0 + kramdown-parser-gfm 1.1.0)

Verified against the oracle build and/or gem source, 2026-11-30:

- **Smart quotes** on text content only: U+2018/2019/201C/201D characters
  (not entities). Code spans, raw HTML and attribute values are untouched.
- **Typographic symbols**: `...` → … (U+2026) in text. Closed subset — the
  other kramdown rules (`--`→ndash, `---`→mdash, guillemets) do not occur
  in this site's body text; add them here if the site gains them.
- **Task lists** (kramdown-parser-gfm `parse_list`, gem source verified):
  a task item is one whose first paragraph starts with `[ ] `/`[x] `;
  once ANY direct item of the list is a task, ALL items from that point on
  get `class="task-list-item"` — plain siblings included; items before the
  first checkbox stay plain. The list itself gets `class="task-list"`.
  No space between the `<input … />` and the item text (the marker regex
  consumes it).
- **Images**: every site image is a standalone paragraph, rendered as
  `<p><img src=… alt=… [class=…] /></p>`. Inline images in running text do
  not occur; if they ever do, goldmark's native renderer (paragraph-wrapped)
  is the fallback.
- **`<mailto:ADDR>` autolinks**: link TEXT is the bare address —
  `<a href="mailto:x@y.z">x@y.z</a>` (goldmark would include `mailto:`).
- **Bare URLs in text stay plain** — kramdown does not autolink, so shelve
  must NOT enable goldmark's Linkify extension (oracle: esp-thermal-camera
  keeps `https://anything.anywhere` as text). GFM Tables are unused too;
  only Strikethrough + TaskList from the GFM bundle.
- **Footnote backlink arrow**: bare `&#8617;`, no U+FE0E variation selector.
- **Void elements self-close** (`<br />`, `<input … />`); entities are
  decoded to characters then re-escaped for `< > & " '` (so `&nbsp;` →
  U+00A0 character, `&lt;TM&gt;` stays escaped).

### Known deviations (owner-approved)

- **Code blocks**: plain `<pre><code>` — fenced with a language keeps only
  the `language-*` class on `<code>`. The oracle's Rouge wrapper divs and
  token spans are NOT reproduced. Owner decision 2026-11-30 ("skip code
  highlighting altogether, just render it as a pre block").
  `scripts/diffcheck.py` therefore compares code blocks by content only.

### Pipeline semantics (Jekyll source verified)

- **`.html`/`.htm` documents are Liquid-only** — Jekyll runs markdown
  converters by file extension, so 404.html and projects/index.html never
  pass through kramdown; their raw HTML stays byte-exact (blank lines inside
  `<div>` included). Only `.md` bodies get markdown rendering.
- **Post ordering**: date ascending with tie-break path ascending (Jekyll
  `document.rb#<=>`) — for equal dates the EARLIER filename is OLDER. This
  decides SELECT PREV/NEXT on same-date posts (oracle: icedip older than
  wiprog, both 2023-05-06).

## Permalinks

Patterns only — concrete output paths live in the generated table below:

- posts: `/:categories/:year/:month/:day/:basename.html` — basename is the
  **filename** stem (date prefix removed), *not* the title slug
- pages: path-preserving `.md` → `.html`
- explicit `permalink:` overrides (404.html)

> ⚠️ If you are reading this to write a URL somewhere: do not type the
> concrete post paths from memory. Copy them from the table below (it is
> generated) or from `make oracle` output, and run `make check`. See
> `docs/experiments/url-separators/` for why this warning exists.

## Expected output tree (generated — do not edit by hand)

Generated from the oracle build. Regenerate with:

```sh
(cd ../oneday.comesfrom.space/_site && find . -type f | sed 's|^\./||' | sort)
```

```
404.html
CNAME
about.html
contact.html
css/3270-Regular.ttf
css/3270font.LICENSE.txt
css/layout.css
css/style-amber.css
css/style-cyan.css
css/style-hackerman.css
css/style-mauve.css
css/style-plain.css
css/style-spcct.css
dectime.html
docs/2023/12/05/esp-thermal-camera.html
favicon.ico
feed.xml
img/aircat/bare-pcb.jpg
img/aircat/prototype.jpg
img/aircat/ratsnest.jpg
img/aircat/sample-data.png
img/bitforge/bitforge-screen.png
img/dither/closeup-scaled.png
img/esp-thermal/esp-thermal-wiring.jpg
img/esp-thermal/thermal-hand.jpg
img/esp-thermal/thermug.gif
img/icedip/icedip-blinky.gif
img/icedip/icedip-george.jpg
img/icedip/icedip-pinout.jpg
img/icedip/icedip-progheader.jpg
img/icedip/icedip-testpoints.jpg
img/icedip/icedip-v0.pdf
img/icedip/microbuck-bottom.jpg
img/icedip/microbuck-top.jpg
img/minivolt/minivolt-off.jpg
img/minivolt/minivolt-pack.jpg
img/minivolt/minivolt-test-1.jpg
img/minivolt/minivolt-test-2.jpg
img/minivolt/minivolt-v0.pdf
img/minivolt/vref-hack.jpg
img/wiprog/wiprog-prototype.jpg
img/wiprog/wiprog-ui.png
img/xrisc3l/fibonacci.png
img/xrisc3l/fibonacci.x3
img/xrisc3l/fibonacci2.x3
img/xrisc3l/mult.x3
img/xrisc3l/overview-rain.png
img/xrisc3l/xrisc-microarch.png
img/xrisc3l/xrisc23_LIGHT.txt
img/xrisc3l/xrisc3Lcompiler.jar
img/xrisc3l/xrisc3_LIGHT.txt
index.html
js/dithering.js
js/stylechanger.js
project/2023/05/06/icedip.html
project/2023/05/06/wiprog.html
project/2023/05/07/minecraft-xrisc-3l.html
project/2023/05/09/minivolt.html
project/2023/05/16/aircat.html
project/2025/11/21/dectime.html
project/2026/11/28/bitforge.html
project/2026/11/29/dithering.html
projects/index.html
projects/list.html
settings.html
shader/dither.frag
shader/dither.vert
unfinished.html
```
