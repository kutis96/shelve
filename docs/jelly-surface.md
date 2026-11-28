# The Jekyll surface shelve must support

This is the closed inventory of everything oneday.comesfrom.space uses from
Jekyll. Shelve implements exactly this — and only grows when the site
grows. **When the site adds a new tag, filter, construct, or plugin
behaviour, update this file first**: it is the contract, and the oracle
diff + `scripts/verify-urls.sh` are the tests.

Inventory date: 2026-11-28. Site state: 8 posts, 3 layouts, 6 includes,
plugins `jekyll-paginate` + `jekyll-feed`[1].

[1] jekyll-feed is in the site's Gemfile but is **explicitly out of scope**
for shelve (owner decision 2026-11-28: unused, never referenced from the
site). Shelve ignores the entry.

## Config

See requirements FR-2 for the key table. Note: `baseurl` and `url` are
empty strings on this site — `prepend: site.baseurl` must still produce the
correct (unchanged) path.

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
projects/index.html
projects/list.html
settings.html
shader/dither.frag
shader/dither.vert
unfinished.html
```
