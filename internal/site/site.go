// Package site defines the data model exposed to templates: site, pages,
// posts, and the paginator. Field names mirror Jekyll's template variables
// (site.title, page.url, post.date, paginator.posts, ...).
package site

import "time"

// Kind distinguishes the two document kinds.
type Kind int

const (
	KindPage Kind = iota
	KindPost
)

// Doc is one renderable document: a page or a post.
//
// Jekyll exposes pages and posts through the same variable surface (page.*,
// post.*); one type keeps the template engine simple.
type Doc struct {
	Kind Kind

	// Path is the source path relative to the site root, e.g.
	// "_posts/2023-05-06-icedip.md" or "projects/list.md".
	// (Filenames keep their conventional dash-separated date prefix.)
	Path string

	// URL is the final output path relative to the site root.
	//
	// NOTE: in post URLs the date is three separate path segments, per the
	// permalink pattern in docs/requirements.md §FR-5. See
	// docs/experiments/url-separators/ before writing any concrete post URL
	// by hand, and verify with scripts/verify-urls.sh.
	URL string

	// Data holds front-matter fields (title, categories, tags, meta, ...)
	// plus computed ones (date, excerpt, content). The template engine
	// resolves dotted lookups (page.title, post.date) against this map.
	Data map[string]any

	// Content is the fully rendered HTML body.
	Content string
	// Excerpt is the rendered HTML of the body part before
	// excerpt_separator ("" when the separator is absent).
	Excerpt string

	// Prev and Next link a post to its neighbours in Site.Posts order
	// (newest first); nil for pages and for the first/last post.
	// (Jekyll: page.previous / page.next.)
	Prev *Doc
	Next *Doc
}

// Site is the top-level object exposed to templates as `site`.
type Site struct {
	// Time is the build timestamp in the configured timezone (best effort).
	Time time.Time

	// Pages are non-post documents in a stable (path-sorted) order.
	// Templates re-sort as needed (the sidebar does `sort:"title"`).
	Pages []*Doc

	// Posts are the _posts documents, newest first.
	Posts []*Doc
}

// Paginator is the jekyll-paginate surface for one paginated page and one
// page number within it (FR-9).
type Paginator struct {
	// Page is the 1-based page number.
	Page int
	// TotalPages and TotalPosts describe the whole collection.
	TotalPages int
	TotalPosts int
	// Posts are the documents on this page only.
	Posts []*Doc

	// PreviousPage and NextPage are 1-based neighbours; 0 means
	// "no neighbour" (Jekyll: truthiness of paginator.previous_page /
	// paginator.next_page).
	PreviousPage int
	NextPage     int

	// PreviousPagePath and NextPagePath are the URL paths of the neighbours
	// (paginate_path with :num substituted, index document included).
	// "" when absent.
	PreviousPagePath string
	NextPagePath     string
}
