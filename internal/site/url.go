package site

import (
	"fmt"
	"path"
	"strings"
)

// PostURL builds the default permalink for a post:
//
//	/:categories/:year/:month/:day/:basename.html
//
// filename is the post's file name (date-prefix + stem + extension, e.g.
// the 2023-05-06-icedip.md form), datePrefix its leading "YYYY-MM-DD"
// prefix, and categories the front-matter categories (none → no category
// segment).
//
// The basename is the FILENAME stem minus the date prefix — NOT a
// slugified title. Verified against the oracle (docs/requirements.md FR-5):
// the bitforge post's long title still yields the short filename-based URL.
func PostURL(filename, datePrefix string, categories []string) (string, error) {
	parts := strings.Split(datePrefix, "-")
	if len(parts) != 3 {
		return "", fmt.Errorf("site: post %q has no parseable date prefix %q", filename, datePrefix)
	}
	stem := strings.TrimPrefix(filename, datePrefix+"-")
	stem = strings.TrimSuffix(stem, path.Ext(stem))
	if stem == "" {
		return "", fmt.Errorf("site: post %q has an empty basename", filename)
	}
	seg := make([]string, 0, len(categories)+4)
	seg = append(seg, categories...)
	seg = append(seg, parts[0], parts[1], parts[2], stem+".html")
	return strings.Join(seg, "/"), nil
}

// PageURL builds the path-preserving permalink for a page: the source path
// with a .md extension mapped to .html (a .html page keeps its path).
func PageURL(relPath string) string {
	if strings.HasSuffix(relPath, ".md") {
		relPath = strings.TrimSuffix(relPath, ".md") + ".html"
	}
	return relPath
}

// Permalink applies an explicit permalink: front-matter value, overriding
// the default for the document. Jekyll semantics as used on this site: a
// leading "/" is stripped; a trailing "/" denotes a directory (index
// document); a plain path is used as-is.
func Permalink(p string) string {
	p = strings.TrimPrefix(p, "/")
	if strings.HasSuffix(p, "/") {
		p += "index.html"
	}
	return p
}
