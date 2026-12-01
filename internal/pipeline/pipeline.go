// Package pipeline orchestrates a full site build.
//
// Per-document order follows Jekyll exactly (verified against the oracle,
// docs/architecture.md §Pipeline):
//
//  1. split the raw body on excerpt_separator (first occurrence; the
//     separator stays in the full content, Jekyll-style)
//  2. Liquid over the raw body and over the raw excerpt
//     ({% link %} etc. must work inside markdown link targets)
//  3. markdown (goldmark) over each — the layout is NOT re-run through
//     markdown: the oracle keeps layout HTML byte-exact (indented raw HTML
//     included), which re-parsing would corrupt
//  4. the layout chain (innermost first), Liquid only, with the rendered
//     body as {{ content }}
//
// Collections (FR-9): posts claim collections via front matter
// (`collections:`); a collection exists when it is claimed and an index
// document lives at /<name>/ ("projects" → /projects/:num/). Each is rendered
// once per page number with a page-specific paginator scope; page 1 keeps the
// document's own URL, page N≥2 lands at /<name>/N/.
package pipeline

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/kutis96/shelve/internal/config"
	"github.com/kutis96/shelve/internal/frontmatter"
	"github.com/kutis96/shelve/internal/liquid"
	"github.com/kutis96/shelve/internal/markdown"
	"github.com/kutis96/shelve/internal/site"
)

// ---------------------------------------------------------------------------
// Build
// ---------------------------------------------------------------------------

// Build renders the site rooted at source into outDir, replacing stale
// outputs from previous builds.
func Build(source, outDir string) error {
	b := &builder{
		root:    source,
		out:     outDir,
		layouts: map[string]*layout{},
		linkOf:  map[string]string{},
		written: map[string]bool{},
	}
	return b.run()
}

type builder struct {
	root     string
	out      string
	outRel   string // output dir relative to root, "" when outside the source tree
	cfg      *config.Config
	tz       *time.Location
	siteTime time.Time
	eng      *liquid.Engine
	layouts  map[string]*layout
	docs     []*doc
	posts    []*doc
	pages    []*doc
	static   []string // source-relative asset paths, copied byte-for-byte
	linkOf   map[string]string
	written  map[string]bool // output-relative paths produced by this build
	collections []*collection // paginated collections (FR-9), sorted by name
	collOut     []collPage    // rendered pages across all collections, in output order
}

// collection is one paginated index: the document at /<name>/ plus the posts
// that claim it via front matter `collections:`. The name maps to URLs by
// convention — "projects" → /projects/:num/, "tags/arduino" →
// /tags/arduino/:num/.
type collection struct {
	name  string
	doc   *doc // index document; doc.url == name + "/index.html"
	posts []*doc // claiming posts, in b.posts order (newest first)
}

// collPage is one rendered page of a collection.
type collPage struct {
	coll *collection
	page int
	path string
	html string
}

// doc is one renderable document: a post or a page.
type doc struct {
	kind site.Kind
	path string // source-relative, slash-separated
	url  string // output path on disk, relative, slash-separated
	fm   map[string]any
	body string // raw body after front matter
	date time.Time // posts only
	prev *doc // Jekyll page.previous (the OLDER post)
	next *doc // Jekyll page.next (the NEWER post)

	// Rendered stages (renderDoc).
	excerptHTML string
	contentHTML string
	outputHTML  string // final, after the layout chain
}

// layout is a _layouts document: its Liquid body plus the parent layout
// named by its front matter ("" for the outermost).
type layout struct {
	name   string
	body   string
	parent string
}

func (b *builder) run() error {
	cfg, err := config.Load(filepath.Join(b.root, "_config.yml"))
	if err != nil {
		return err
	}
	b.cfg = cfg

	// Best-effort timezone (FR-11): configured zone, else host local.
	b.tz = time.Local
	if cfg.Timezone != "" {
		if loc, err := time.LoadLocation(cfg.Timezone); err == nil {
			b.tz = loc
		}
	}
	b.siteTime = time.Now().In(b.tz)

	if absOut, err := filepath.Abs(b.out); err == nil {
		if absRoot, err2 := filepath.Abs(b.root); err2 == nil {
			if rel, err3 := filepath.Rel(absRoot, absOut); err3 == nil && rel != "." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
				b.outRel = filepath.ToSlash(rel)
			}
		}
	}

	if err := b.discover(); err != nil {
		return err
	}
	if err := b.buildModel(); err != nil {
		return err
	}

	b.eng = liquid.New(liquid.Options{
		IncludesDir:  filepath.Join(b.root, "_includes"),
		LinkResolver: b.resolveLink,
	})

	if err := b.renderAll(); err != nil {
		return err
	}
	if err := b.outputAll(); err != nil {
		return err
	}
	if err := b.cleanupStale(); err != nil {
		return err
	}
	return nil
}

// ---------------------------------------------------------------------------
// Discovery
// ---------------------------------------------------------------------------

// Jekyll's default exclusions that are not hidden files (hidden files are
// skipped wholesale). CNAME is deliberately NOT excluded: the oracle copies
// it byte-for-byte.
var defaultExcludedFiles = map[string]bool{
	"Gemfile": true, "Gemfile.lock": true, "Rakefile": true,
}
var defaultExcludedDirs = map[string]bool{
	"log": true, "node_modules": true, "vendor": true, "_site": true,
}

func (b *builder) discover() error {
	return filepath.WalkDir(b.root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(b.root, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if rel == "." {
			return nil
		}
		if d.IsDir() {
			if strings.HasPrefix(d.Name(), ".") || defaultExcludedDirs[d.Name()] || rel == b.outRel {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasPrefix(d.Name(), ".") || defaultExcludedFiles[d.Name()] || b.isExcluded(rel) {
			return nil
		}

		switch {
		case strings.HasPrefix(rel, "_posts/") && isMarkdown(d.Name()):
			dm, body, err := b.readDoc(p, rel)
			if err != nil {
				return err
			}
			b.docs = append(b.docs, &doc{kind: site.KindPost, path: rel, fm: dm, body: body})

		case strings.HasPrefix(rel, "_layouts/") && (isMarkdown(d.Name()) || isHTML(d.Name())):
			dm, body, err := b.readDoc(p, rel)
			if err != nil {
				return err
			}
			l := &layout{name: strings.TrimSuffix(d.Name(), path.Ext(d.Name())), body: body}
			if s, ok := dm["layout"].(string); ok {
				l.parent = s
			}
			b.layouts[l.name] = l

		case strings.HasPrefix(rel, "_"):
			return nil // _includes and any other underscore dir are not content

		case isMarkdown(d.Name()) || isHTML(d.Name()):
			dm, body, err := b.readDoc(p, rel)
			if err != nil {
				return err
			}
			if dm == nil {
				if isHTML(d.Name()) {
					b.static = append(b.static, rel) // .html without front matter: plain asset
					return nil
				}
				dm = map[string]any{}
			}
			b.docs = append(b.docs, &doc{kind: site.KindPage, path: rel, fm: dm, body: body})

		default:
			b.static = append(b.static, rel)
		}
		return nil
	})
}

func (b *builder) readDoc(p, rel string) (map[string]any, string, error) {
	data, err := os.ReadFile(p)
	if err != nil {
		return nil, "", fmt.Errorf("pipeline: %s: %w", rel, err)
	}
	fm, body, err := frontmatter.Split(data)
	if err != nil {
		return nil, "", fmt.Errorf("pipeline: %s: %w", rel, err)
	}
	return fm, body, nil
}

func (b *builder) isExcluded(rel string) bool {
	for _, e := range b.cfg.Exclude {
		e = strings.Trim(strings.TrimPrefix(e, "/"), "/")
		if e != "" && (rel == e || path.Base(rel) == e) {
			return true
		}
	}
	return false
}

func isMarkdown(name string) bool {
	e := strings.ToLower(filepath.Ext(name))
	return e == ".md" || e == ".markdown"
}

func isHTML(name string) bool {
	e := strings.ToLower(filepath.Ext(name))
	return e == ".html" || e == ".htm"
}

// ---------------------------------------------------------------------------
// Data model: URLs, ordering, prev/next, pagination target
// ---------------------------------------------------------------------------

func (b *builder) buildModel() error {
	var posts, pages []*doc
	for _, d := range b.docs {
		switch d.kind {
		case site.KindPost:
			posts = append(posts, d)
		default:
			pages = append(pages, d)
		}
	}

	for _, d := range posts {
		parts := strings.SplitN(path.Base(d.path), "-", 4)
		if len(parts) != 4 {
			return fmt.Errorf("%s: post filename must start with YYYY-MM-DD", d.path)
		}
		y, e1 := strconv.Atoi(parts[0])
		m, e2 := strconv.Atoi(parts[1])
		day, e3 := strconv.Atoi(parts[2])
		if e1 != nil || e2 != nil || e3 != nil ||
			y < 1000 || m < 1 || m > 12 || day < 1 || day > 31 {
			return fmt.Errorf("%s: unparseable date prefix in %q", d.path, path.Base(d.path))
		}
		d.date = time.Date(y, time.Month(m), day, 0, 0, 0, 0, b.tz)
	}

	// Jekyll order (document.rb#<=>): date ascending, tie-break path
	// ascending — i.e. for equal dates the EARLIER filename is OLDER.
	// We keep newest first, so both keys reverse: date descending, then
	// path descending. Verified against the oracle's SELECT PREV/NEXT on
	// the two 2023-05-06 posts (icedip older than wiprog).
	sort.Slice(posts, func(i, j int) bool {
		if !posts[i].date.Equal(posts[j].date) {
			return posts[i].date.After(posts[j].date)
		}
		return posts[i].path > posts[j].path
	})
	for i, d := range posts {
		if i+1 < len(posts) {
			d.prev = posts[i+1] // Jekyll page.previous = the OLDER post
		}
		if i > 0 {
			d.next = posts[i-1] // Jekyll page.next = the NEWER post
		}
	}
	sort.Slice(pages, func(i, j int) bool { return pages[i].path < pages[j].path })
	b.posts, b.pages = posts, pages

	// URLs come after dates exist (post permalinks embed the date).
	for _, d := range b.docs {
		var err error
		d.url, err = b.docURL(d)
		if err != nil {
			return fmt.Errorf("pipeline: %s: %w", d.path, err)
		}
		b.linkOf[d.path] = jekyllURL(d.url)
	}

	// Collections (FR-9): posts claim collections in front matter; a
	// collection exists when it is claimed and an index document lives at
	// /<name>/. Name maps to URL by convention ("projects" → /projects/:num/).
	b.discoverCollections()
	return nil
}

func (b *builder) discoverCollections() {
	if b.cfg.Paginate <= 0 {
		return
	}
	claims := map[string][]*doc{}
	for _, p := range b.posts {
		list, ok := p.fm["collections"].([]any)
		if !ok {
			continue
		}
		seen := map[string]bool{}
		for _, v := range list {
			name, ok := v.(string)
			if !ok || name == "" {
				continue
			}
			name = strings.Trim(name, "/")
			if name == "" || seen[name] {
				continue
			}
			seen[name] = true
			claims[name] = append(claims[name], p)
		}
	}
	names := make([]string, 0, len(claims))
	for n := range claims {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, name := range names {
		want := name + "/index.html"
		var d *doc
		for _, doc := range b.docs {
			if doc.url == want {
				d = doc
				break
			}
		}
		if d == nil {
			fmt.Fprintf(os.Stderr, "shelve: warning: %d post(s) claim collection %q but no index document exists at /%s/\n", len(claims[name]), name, name)
			continue
		}
		b.collections = append(b.collections, &collection{name: name, doc: d, posts: claims[name]})
	}
}

func (b *builder) docURL(d *doc) (string, error) {
	if p, ok := d.fm["permalink"].(string); ok && p != "" {
		return site.Permalink(p), nil
	}
	if d.kind == site.KindPost {
		return site.PostURL(path.Base(d.path), d.date.Format("2006-01-02"), categories(d.fm))
	}
	return site.PageURL(d.path), nil
}

func categories(fm map[string]any) []string {
	list, ok := fm["categories"].([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(list))
	for _, v := range list {
		if s, ok := v.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

// jekyllURL maps an on-disk output path to the absolute URL Jekyll exposes
// as page.url / post.url: a leading slash, and index documents resolve to
// their directory ("index.html" → "/", "projects/index.html" → "/projects/").
// Verified against the oracle sidebar and canonical links.
func jekyllURL(rel string) string {
	if strings.HasSuffix(rel, "index.html") {
		return "/" + strings.TrimSuffix(rel, "index.html")
	}
	return "/" + rel
}

// numPath is the output path of page N ("projects/2/index.html").
func (c *collection) numPath(n int) string {
	return c.name + "/" + strconv.Itoa(n) + "/index.html"
}

// neighborPath is the neighbour URL for prev/next links ("/projects/2/").
func (c *collection) neighborPath(n int) string {
	return "/" + c.name + "/" + strconv.Itoa(n) + "/"
}

// totalPages is the page count at per-page size per.
func (c *collection) totalPages(per int) int {
	if per <= 0 {
		per = 1
	}
	return (len(c.posts) + per - 1) / per
}

// ---------------------------------------------------------------------------
// Rendering
// ---------------------------------------------------------------------------

func (b *builder) renderAll() error {
	// Posts and non-index pages first: none of them read `paginator`
	// (verified by template inventory), and collection indexes need their
	// rendered excerpts, so they go last.
	index := map[*doc]bool{}
	for _, c := range b.collections {
		index[c.doc] = true
	}
	for _, d := range b.docs {
		if index[d] {
			continue
		}
		if err := b.renderDoc(d, nil); err != nil {
			return err
		}
	}

	for _, c := range b.collections {
		for p := 1; p <= c.totalPages(b.cfg.Paginate); p++ {
			if err := b.renderDoc(c.doc, b.paginatorScope(c, p)); err != nil {
				return err
			}
			path := c.doc.url // page 1 keeps the document's own URL
			if p > 1 {
				path = c.numPath(p)
			}
			b.collOut = append(b.collOut, collPage{coll: c, page: p, path: path, html: c.doc.outputHTML})
		}
	}
	return nil
}

func (b *builder) renderDoc(d *doc, pag map[string]any) error {
	scope := b.docScope(d, pag)

	// Excerpt semantics differ by kind (Jekyll source, verified):
	//   posts: the rendered part before the first excerpt_separator; when the
	//          separator is absent the whole content (Jekyll::Excerpt#extract_excerpt)
	//   pages: the front-matter `excerpt` field verbatim, else empty — no
	//          separator splitting at all (Jekyll::Page#excerpt). This site's
	//          pages have none, so head.html falls back to site.description.
	var err error
	if d.kind == site.KindPost {
		excerptRaw := d.body
		if sep := b.cfg.ExcerptSeparator; sep != "" {
			if i := strings.Index(d.body, sep); i >= 0 {
				excerptRaw = d.body[:i]
			}
		}
		d.excerptHTML, err = b.renderBody(d, excerptRaw, scope)
		if err != nil {
			return fmt.Errorf("%s (excerpt): %w", d.path, err)
		}
	} else if s, ok := d.fm["excerpt"].(string); ok {
		d.excerptHTML = s
	}

	d.contentHTML, err = b.renderBody(d, d.body, scope)
	if err != nil {
		return fmt.Errorf("%s (content): %w", d.path, err)
	}

	if pageScope, ok := scope["page"].(map[string]any); ok {
		pageScope["excerpt"] = d.excerptHTML
		pageScope["content"] = d.contentHTML
	}

	out := d.contentHTML
	seen := map[string]bool{}
	name, _ := d.fm["layout"].(string)
	for name != "" {
		if seen[name] {
			return fmt.Errorf("%s: layout cycle at %q", d.path, name)
		}
		seen[name] = true
		l, ok := b.layouts[name]
		if !ok {
			return fmt.Errorf("%s: unknown layout %q", d.path, name)
		}
		ls := make(map[string]any, len(scope)+1)
		for k, v := range scope {
			ls[k] = v
		}
		ls["content"] = out
		out, err = b.eng.Render(l.body, ls)
		if err != nil {
			return fmt.Errorf("%s (layout %s): %w", d.path, name, err)
		}
		name = l.parent
	}
	d.outputHTML = out
	return nil
}

// renderBody is the Jekyll order: Liquid first, then the converter — and
// only for markdown documents. .html/.htm docs are Liquid-only (Jekyll runs
// converters by file extension); the oracle keeps their raw HTML byte-exact,
// blank lines inside <div> included.
func (b *builder) renderBody(d *doc, raw string, scope map[string]any) (string, error) {
	s, err := b.eng.Render(raw, scope)
	if err != nil {
		return "", err
	}
	if !isMarkdown(path.Base(d.path)) {
		return s, nil
	}
	return markdown.Render(s)
}

// ---------------------------------------------------------------------------
// Template scopes
// ---------------------------------------------------------------------------

func (b *builder) docScope(d *doc, pag map[string]any) map[string]any {
	pageScope := map[string]any{
		"path": d.path,
		"url":  jekyllURL(d.url),
	}
	for k, v := range d.fm {
		pageScope[k] = v
	}
	if d.kind == site.KindPost {
		pageScope["date"] = d.date
	}
	if d.prev != nil {
		pageScope["previous"] = neighborScope(d.prev)
	}
	if d.next != nil {
		pageScope["next"] = neighborScope(d.next)
	}

	siteScope := map[string]any{}
	for k, v := range b.cfg.Raw {
		siteScope[k] = v
	}
	siteScope["time"] = b.siteTime
	siteScope["pages"] = b.pageListScope()

	scope := map[string]any{
		"site":      siteScope,
		"page":      pageScope,
		"paginator": pag,
	}
	if d.kind == site.KindPost {
		scope["post"] = pageScope
	}
	return scope
}

func neighborScope(d *doc) map[string]any {
	m := map[string]any{"url": jekyllURL(d.url)}
	if s, ok := d.fm["title"].(string); ok {
		m["title"] = s
	}
	if !d.date.IsZero() {
		m["date"] = d.date
	}
	return m
}

func (b *builder) pageListScope() []any {
	out := make([]any, 0, len(b.pages))
	for _, p := range b.pages {
		m := map[string]any{
			"path": p.path,
			"url":  jekyllURL(p.url),
		}
		for k, v := range p.fm {
			m[k] = v
		}
		out = append(out, m)
	}
	return out
}

// paginatorScope is the jekyll-paginate surface for collection c, page N (1-based).
// Absent neighbours omit their keys (nil → falsy in templates), matching
// the oracle's `{% if paginator.previous_page %}` usage.
func (b *builder) paginatorScope(c *collection, page int) map[string]any {
	per := b.cfg.Paginate
	if per <= 0 {
		per = 1
	}
	total := c.totalPages(per)
	if page < 1 {
		page = 1
	}
	if total > 0 && page > total {
		page = total
	}

	items := make([]any, 0, per)
	lo := (page - 1) * per
	hi := lo + per
	if hi > len(c.posts) {
		hi = len(c.posts)
	}
	for _, p := range c.posts[lo:hi] {
		m := map[string]any{
			"url":     jekyllURL(p.url),
			"date":    p.date,
			"excerpt": p.excerptHTML,
			"content": p.contentHTML,
		}
		if s, ok := p.fm["title"].(string); ok {
			m["title"] = s
		}
		items = append(items, m)
	}

	s := map[string]any{
		"page":        page,
		"per_page":    per,
		"posts":       items,
		"total_posts": len(c.posts),
		"total_pages": total,
	}
	if page > 1 {
		s["previous_page"] = page - 1
		s["previous_page_path"] = c.neighborPath(page - 1)
	}
	if page < total {
		s["next_page"] = page + 1
		s["next_page_path"] = c.neighborPath(page + 1)
	}
	return s
}

// ---------------------------------------------------------------------------
// Output
// ---------------------------------------------------------------------------

func (b *builder) outputAll() error {
	index := map[*doc]bool{}
	for _, c := range b.collections {
		index[c.doc] = true
	}
	for _, d := range b.docs {
		if index[d] {
			continue
		}
		if err := b.writeDoc(d.url, d.outputHTML); err != nil {
			return err
		}
	}
	for _, po := range b.collOut {
		if err := b.writeDoc(po.path, po.html); err != nil {
			return err
		}
		// Page 1 is also reachable at its /1/ alias so the uniform /N/ prev/next
		// links (neighborPath) all resolve. Emitted only for multi-page
		// collections: a single page has no neighbours and stays byte-identical.
		if po.page == 1 && po.coll.totalPages(b.cfg.Paginate) >= 2 {
			if err := b.writeDoc(po.coll.numPath(1), po.html); err != nil {
				return err
			}
		}
	}
	for _, s := range b.static {
		if err := b.copyStatic(s); err != nil {
			return err
		}
	}
	return nil
}

func (b *builder) writeDoc(rel, content string) error {
	dst := filepath.Join(b.out, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return fmt.Errorf("pipeline: %s: %w", rel, err)
	}
	if err := os.WriteFile(dst, []byte(content), 0o644); err != nil {
		return fmt.Errorf("pipeline: %s: %w", rel, err)
	}
	b.written[rel] = true
	return nil
}

func (b *builder) copyStatic(rel string) error {
	src := filepath.Join(b.root, filepath.FromSlash(rel))
	dst := filepath.Join(b.out, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return fmt.Errorf("pipeline: %s: %w", rel, err)
	}
	in, err := os.Open(src)
	if err != nil {
		return fmt.Errorf("pipeline: %s: %w", rel, err)
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return fmt.Errorf("pipeline: %s: %w", rel, err)
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return fmt.Errorf("pipeline: %s: %w", rel, err)
	}
	if err := out.Close(); err != nil {
		return fmt.Errorf("pipeline: %s: %w", rel, err)
	}
	b.written[rel] = true
	return nil
}

// cleanupStale removes outputs from earlier builds that this build did not
// produce, then prunes empty directories.
func (b *builder) cleanupStale() error {
	err := filepath.WalkDir(b.out, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(b.out, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if rel != "." && !b.written[rel] {
			if err := os.Remove(p); err != nil {
				return fmt.Errorf("pipeline: removing stale %s: %w", rel, err)
			}
		}
		return nil
	})
	if err != nil {
		return err
	}

	var dirs []string
	filepath.WalkDir(b.out, func(p string, d fs.DirEntry, err error) error {
		if err == nil && d.IsDir() && p != b.out {
			dirs = append(dirs, p)
		}
		return nil
	})
	sort.Sort(sort.Reverse(sort.StringSlice(dirs))) // deepest first
	for _, dir := range dirs {
		if entries, err := os.ReadDir(dir); err == nil && len(entries) == 0 {
			os.Remove(dir)
		}
	}
	return nil
}

// resolveLink implements the {% link %} tag: a source-relative document path
// becomes its absolute output URL (oracle: href="/project/…", "/dectime.html").
func (b *builder) resolveLink(p string) (string, error) {
	rel := filepath.ToSlash(strings.TrimPrefix(p, "./"))
	if u, ok := b.linkOf[rel]; ok {
		return u, nil
	}
	return "", fmt.Errorf("link %q: not a site document (closed subset — see docs/jelly-surface.md)", p)
}
