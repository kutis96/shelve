package liquid

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestOutputAndNil(t *testing.T) {
	tests := []struct {
		tpl   string
		scope map[string]any
		want  string
	}{
		{"hello {{ page.title }}", map[string]any{"page": map[string]any{"title": "HELLO.TXT"}}, "hello HELLO.TXT"},
		{"{{ page.missing }}", map[string]any{"page": map[string]any{}}, ""},
		{"{{ nosuch.var }}", nil, ""},
		{"a {{ 1 }} b", nil, "a 1 b"},
	}
	for _, tt := range tests {
		e := New(Options{})
		got, err := e.Render(tt.tpl, tt.scope)
		if err != nil {
			t.Errorf("%q: %v", tt.tpl, err)
			continue
		}
		if got != tt.want {
			t.Errorf("%q = %q, want %q", tt.tpl, got, tt.want)
		}
	}
}

func TestIfElse(t *testing.T) {
	e := New(Options{})
	withTitle := map[string]any{"page": map[string]any{"title": "X"}}
	noTitle := map[string]any{"page": map[string]any{}}

	if got, _ := e.Render("{% if page.title %}A{% else %}B{% endif %}", withTitle); got != "A" {
		t.Errorf("if/true = %q, want A", got)
	}
	if got, _ := e.Render("{% if page.title %}A{% else %}B{% endif %}", noTitle); got != "B" {
		t.Errorf("if/false = %q, want B", got)
	}

	// head.html pattern: title escape fallback
	tpl := `{% if page.title %}{{ page.title | escape }}{% else %}{{ site.title | escape }}{% endif %}`
	scope := map[string]any{
		"page": map[string]any{"title": "A <B>"},
		"site": map[string]any{"title": "SITE"},
	}
	if got, _ := e.Render(tpl, scope); got != "A &lt;B&gt;" {
		t.Errorf("escape fallback = %q", got)
	}
	if got, _ := e.Render(tpl, map[string]any{"page": map[string]any{}, "site": map[string]any{"title": "SITE"}}); got != "SITE" {
		t.Errorf("fallback = %q, want SITE", got)
	}
}

func TestUnlessOr(t *testing.T) {
	e := New(Options{})
	tpl := `{% unless paginator.previous_page or paginator.next_page %}NO MORE RESULTS{% endunless %}`

	none := map[string]any{"paginator": map[string]any{}}
	if got, _ := e.Render(tpl, none); got != "NO MORE RESULTS" {
		t.Errorf("both absent = %q, want NO MORE RESULTS", got)
	}
	prev := map[string]any{"paginator": map[string]any{"previous_page": 1}}
	if got, _ := e.Render(tpl, prev); got != "" {
		t.Errorf("prev present = %q, want empty", got)
	}
	next := map[string]any{"paginator": map[string]any{"next_page": 2}}
	if got, _ := e.Render(tpl, next); got != "" {
		t.Errorf("next present = %q, want empty", got)
	}
}

func TestForAssignSortUniq(t *testing.T) {
	e := New(Options{})
	pages := []any{
		map[string]any{"title": "CONTACT.CGI", "url": "/contact.html"},
		map[string]any{"title": "ABOUT.TXT", "url": "/about.html"},
		map[string]any{"title": "DECTIME.APP", "url": "/dectime.html"},
	}
	scope := map[string]any{
		"site": map[string]any{"pages": pages},
		"page": map[string]any{"title": "ABOUT.TXT"},
	}

	tpl := `{% assign my_pages = site.pages | sort:"title" | uniq:"title" %}{% for p in my_pages %}[{{ p.title }}]{% if p.title == page.title %}*{% endif %}{% endfor %}`
	want := "[ABOUT.TXT]*[CONTACT.CGI][DECTIME.APP]"
	got, err := e.Render(tpl, scope)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}

	// uniq actually dedupes
	dup := map[string]any{"site": map[string]any{"pages": []any{
		map[string]any{"title": "A"}, map[string]any{"title": "A"}, map[string]any{"title": "B"},
	}}}
	got, _ = e.Render(`{% assign pgs = site.pages | uniq:"title" %}{% for p in pgs %}{{ p.title }}{% endfor %}`, dup)
	if got != "AB" {
		t.Errorf("uniq = %q, want AB", got)
	}

	// for over nil iterates nothing (Liquid semantics)
	got, _ = e.Render(`{% for x in page.missing %}X{% endfor %}`, map[string]any{"page": map[string]any{}})
	if got != "" {
		t.Errorf("for over nil = %q, want empty", got)
	}
}

func TestFilters(t *testing.T) {
	e := New(Options{})
	tests := []struct {
		tpl   string
		scope map[string]any
		want  string
	}{
		{`{{ "a<b>&" | escape }}`, nil, "a&lt;b&gt;&amp;"},
		{`{{ "<p>hi</p>" | strip_html }}`, nil, "hi"},
		{`{{ "a
b
c" | strip_newlines }}`, map[string]any{}, "abc"}, // real newlines inside the quoted literal
		{`{{ x | prepend: "" }}`, map[string]any{"x": "/about.html"}, "/about.html"},
		{`{{ x | prepend: p }}`, map[string]any{"x": "/about.html", "p": "/base"}, "/base/about.html"},
		{`{{ u | replace:'index.html','' }}`, map[string]any{"u": "/projects/index.html"}, "/projects/"},
	}
	for _, tt := range tests {
		got, err := e.Render(tt.tpl, tt.scope)
		if err != nil {
			t.Errorf("%q: %v", tt.tpl, err)
			continue
		}
		if got != tt.want {
			t.Errorf("%q = %q, want %q", tt.tpl, got, tt.want)
		}
	}

	// truncate: the RESULT is exactly `length` bytes — Liquid 4.0.4 does
	// input[0...(length-3)] + "..." (oracle fact: truncate:160 → 157 chars + "...").
	long := strings.Repeat("a", 200)
	got, _ := e.Render(`{{ x | truncate: 160 }}`, map[string]any{"x": long})
	if len(got) != 160 || !strings.HasSuffix(got, "...") {
		t.Errorf("truncate len = %d (want 160), suffix ok=%v", len(got), strings.HasSuffix(got, "..."))
	}
	short := "abc"
	if got, _ := e.Render(`{{ x | truncate: 160 }}`, map[string]any{"x": short}); got != "abc" {
		t.Errorf("truncate(short) = %q", got)
	}

	// date filter (oracle formats: "%b %d, %Y" and "%Y")
	when := time.Date(2023, 5, 6, 12, 0, 0, 0, time.UTC)
	if got, _ := e.Render(`{{ d | date: "%b %d, %Y" }}`, map[string]any{"d": when}); got != "May 06, 2023" {
		t.Errorf("date = %q, want 'May 06, 2023'", got)
	}
	if got, _ := e.Render(`{{ d | date: '%Y' }}`, map[string]any{"d": when}); got != "2023" {
		t.Errorf("date %%Y = %q", got)
	}
}

func TestIncludeAndLink(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "part.html"), []byte(`({{ page.title }})`), 0o644); err != nil {
		t.Fatal(err)
	}
	e := New(Options{
		IncludesDir: dir,
		LinkResolver: func(p string) (string, error) {
			if p == "_posts/2023-05-06-icedip.md" {
				return "project/2023-05-06/icedip.html", nil // fixture value; real ones come from the oracle
			}
			return "", errors.New("not found")
		},
	})

	scope := map[string]any{"page": map[string]any{"title": "T"}}
	if got, err := e.Render(`before {% include part.html %} after`, scope); err != nil || got != "before (T) after" {
		t.Errorf("include = %q err=%v", got, err)
	}

	got, err := e.Render(`[x]({% link _posts/2023-05-06-icedip.md %})`, scope)
	if err != nil || !strings.Contains(got, "project/") {
		t.Errorf("link = %q err=%v", got, err)
	}

	if _, err := e.Render(`{% link nope.md %}`, scope); err == nil {
		t.Error("link(missing) should error")
	}
	if _, err := e.Render(`{% include missing.html %}`, scope); err == nil {
		t.Error("include(missing) should error")
	}
}

func TestUnsupportedConstructsError(t *testing.T) {
	e := New(Options{})
	for _, tpl := range []string{
		`{% case x %}{% endcase %}`,
		`{{ "x" | where: "y" }}`,
		`{% capture c %}x{% endcapture %}`,
	} {
		if _, err := e.Render(tpl, nil); err == nil {
			t.Errorf("%q should be rejected (closed subset)", tpl)
		}
	}
}
