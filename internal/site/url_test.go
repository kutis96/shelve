package site

import (
	"os"
	"strings"
	"testing"
)

// Expected output paths come from a committed oracle fixture, generated
// by script from the Jekyll build:
//
//	(cd ../oneday.comesfrom.space/_site && find project docs -type f | sort)
//
// No hand-typed URLs in this test: a model that worked on this repo has a
// demonstrated failure mode of emitting post URLs with the wrong date
// separators (docs/experiments/url-separators/), which bit exactly this
// test on 2026-11-28. The fixture is the only source of expected values.
func TestPostURL_RealPosts(t *testing.T) {
	data, err := os.ReadFile("testdata/oracle-post-urls.txt")
	if err != nil {
		t.Fatalf("reading oracle fixture: %v", err)
	}
	wantSet := map[string]bool{}
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		if line != "" {
			wantSet[line] = true
		}
	}

	// Table inputs are safe to type: filenames (dashes are correct there)
	// and category words. The URLs themselves are computed and checked
	// against the fixture.
	posts := []struct {
		filename   string
		datePrefix string
		cats       []string
	}{
		{"2023-05-06-icedip.md", "2023-05-06", []string{"project"}},
		{"2023-05-06-wiprog.md", "2023-05-06", []string{"project"}},
		{"2023-05-07-minecraft-xrisc-3l.md", "2023-05-07", []string{"project"}},
		{"2023-05-09-minivolt.md", "2023-05-09", []string{"project"}},
		{"2023-05-16-aircat.md", "2023-05-16", []string{"project"}},
		{"2023-12-05-esp-thermal-camera.md", "2023-12-05", []string{"docs"}},
		{"2025-11-21-dectime.md", "2025-11-21", []string{"project"}},
		{"2026-11-28-bitforge.md", "2026-11-28", []string{"project"}},
		{"2026-11-29-dithering.md", "2026-11-29", []string{"project"}},
	}
	if len(posts) != len(wantSet) {
		t.Fatalf("fixture has %d entries, table has %d posts — keep them in sync", len(wantSet), len(posts))
	}

	seen := map[string]bool{}
	for _, p := range posts {
		got, err := PostURL(p.filename, p.datePrefix, p.cats)
		if err != nil {
			t.Errorf("%s: %v", p.filename, err)
			continue
		}
		if seen[got] {
			t.Errorf("duplicate URL computed: %q", got)
		}
		seen[got] = true
		if !wantSet[got] {
			t.Errorf("PostURL(%s, %v) = %q — not in the oracle output set", p.filename, p.cats, got)
		}
	}
	for line := range wantSet {
		if !seen[line] {
			t.Errorf("oracle output %q is not covered by the post table", line)
		}
	}
}

func TestPostURL_BadPrefix(t *testing.T) {
	if _, err := PostURL("no-date.md", "nodate", nil); err == nil {
		t.Error("want error for unparseable date prefix")
	}
}

func TestPageURL(t *testing.T) {
	tests := map[string]string{
		"about.md":          "about.html",
		"projects/list.md":  "projects/list.html",
		"index.md":          "index.html",
		"404.html":          "404.html",
		"projects/index.html": "projects/index.html",
	}
	for in, want := range tests {
		if got := PageURL(in); got != want {
			t.Errorf("PageURL(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestPermalink(t *testing.T) {
	tests := map[string]string{
		"/404.html": "404.html",
		"404.html":  "404.html",
		"/sub/":     "sub/index.html",
	}
	for in, want := range tests {
		if got := Permalink(in); got != want {
			t.Errorf("Permalink(%q) = %q, want %q", in, got, want)
		}
	}
}
