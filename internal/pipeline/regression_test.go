package pipeline

import (
	"bytes"
	"flag"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"testing"
)

// -regressgen regenerates testdata/regress-golden from the current build output
// instead of comparing against it. Use after an INTENDED rendering change (e.g.
// new code-block extensions), then review `git diff` and commit:
//
//	go test ./internal/pipeline/ -regressgen
var updateGoldens = flag.Bool("regressgen", false, "regenerate the regress goldens from current output instead of comparing")

const (
	regressFixture = "testdata/regress"        // representative input site
	regressGolden  = "testdata/regress-golden" // committed expected output
)

// TestBuildRegressionSite is shelve's own rendering regression baseline for the
// full build pipeline. It builds a small representative site (regressFixture)
// that exercises config, layout chaining, includes, pagination across two pages,
// permalinks in two categories, static copy, and exclude — then asserts the
// output tree is byte-identical to the committed goldens (regressGolden).
//
// This baseline does NOT depend on Jekyll or the live site: it pins how shelve
// renders known content so that a change that unintentionally alters existing
// output fails here. Intended rendering changes are made by regenerating the
// goldens (-regressgen) and reviewing the diff.
func TestBuildRegressionSite(t *testing.T) {
	out := t.TempDir()
	if err := Build(regressFixture, out); err != nil {
		t.Fatalf("Build: %v", err)
	}

	got, err := listFiles(out)
	if err != nil {
		t.Fatal(err)
	}
	want, err := listFiles(regressGolden)
	if err != nil {
		t.Fatal(err)
	}

	if *updateGoldens {
		regenerate(t, out, got, want)
		return
	}

	// File-set equality: catches missing/extra files (e.g. an exclude regression
	// that suddenly emits notes.html, or a page that stopped being produced).
	if !sameSet(got, want) {
		t.Fatalf("output file set mismatch:\n got:  %v\n want: %v", sorted(got), sorted(want))
	}

	// Byte-identical content per file (shelve output is deterministic apart from
	// site.time, which this fixture does not use).
	for _, rel := range sorted(got) {
		gb, err := os.ReadFile(filepath.Join(out, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("read got %s: %v", rel, err)
		}
		wb, err := os.ReadFile(filepath.Join(regressGolden, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("read golden %s: %v", rel, err)
		}
		if !bytes.Equal(gb, wb) {
			t.Errorf("%s differs from golden:\n--- got ---\n%s\n--- want (golden) ---\n%s", rel, gb, wb)
		}
	}
}

// regenerate mirrors the built output into regressGolden: writes every current
// file and removes any stale golden no longer produced.
func regenerate(t *testing.T, out string, got, want []string) {
	t.Helper()
	gotSet := make(map[string]bool, len(got))
	for _, g := range got {
		gotSet[g] = true
	}
	for _, w := range want { // drop stale goldens
		if !gotSet[w] {
			if err := os.Remove(filepath.Join(regressGolden, filepath.FromSlash(w))); err != nil && !os.IsNotExist(err) {
				t.Fatalf("remove stale golden %s: %v", w, err)
			}
		}
	}
	for _, g := range got { // write current output
		b, err := os.ReadFile(filepath.Join(out, filepath.FromSlash(g)))
		if err != nil {
			t.Fatalf("read %s: %v", g, err)
		}
		dst := filepath.Join(regressGolden, filepath.FromSlash(g))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dst, b, 0o644); err != nil {
			t.Fatalf("write golden %s: %v", g, err)
		}
	}
	t.Logf("regenerated %d goldens into %s/", len(got), regressGolden)
}

func listFiles(root string) ([]string, error) {
	var out []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		out = append(out, filepath.ToSlash(rel))
		return nil
	})
	return out, err
}

func sorted(s []string) []string {
	r := make([]string, len(s))
	copy(r, s)
	sort.Strings(r)
	return r
}

func sameSet(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	m := make(map[string]bool, len(a))
	for _, x := range a {
		m[x] = true
	}
	for _, y := range b {
		if !m[y] {
			return false
		}
	}
	return true
}
