package pipeline

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Regression: a site with zero posts used to panic in paginatorScope
// (totalPages()==0 clamped page to 0 -> negative slice index). The
// placeholder scope is built for every document, so even sites without
// pagination hit it.
func TestBuildZeroPosts(t *testing.T) {
	out := t.TempDir()
	if err := Build("testdata/zeroposts", out); err != nil {
		t.Fatalf("Build: %v", err)
	}

	data, err := os.ReadFile(filepath.Join(out, "index.html"))
	if err != nil {
		t.Fatalf("reading output index.html: %v", err)
	}
	s := string(data)
	for _, want := range []string{"<title>ZERO</title>", "No posts here."} {
		if !strings.Contains(s, want) {
			t.Errorf("output missing %q:\n%s", want, s)
		}
	}
}
