package config

import "testing"

func TestLoad_RealConfigFixture(t *testing.T) {
	cfg, err := Load("testdata/_config.yml")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if got, want := cfg.Title, "ONEDAY.COMESFROM.SPACE"; got != want {
		t.Errorf("Title = %q, want %q", got, want)
	}
	if got, want := cfg.Author, "Spacecat Industries"; got != want {
		t.Errorf("Author = %q, want %q", got, want)
	}
	// The folded scalar (>-) must collapse to a single-line string.
	wantDesc := "A living graveyard of shelved projects; some of which may yet be finished One Day™"
	if got := cfg.Description; got != wantDesc {
		t.Errorf("Description = %q, want %q", got, wantDesc)
	}
	if cfg.BaseURL != "" || cfg.URL != "" {
		t.Errorf("empty-string baseurl/url not preserved: %q %q", cfg.BaseURL, cfg.URL)
	}
	if got, want := cfg.GitHubUsername, "kutis96"; got != want {
		t.Errorf("GitHubUsername = %q, want %q", got, want)
	}
	if got, want := cfg.Timezone, "Europe/Prague"; got != want {
		t.Errorf("Timezone = %q, want %q", got, want)
	}
	if got, want := cfg.ExcerptSeparator, "<!--more-->"; got != want {
		t.Errorf("ExcerptSeparator = %q, want %q", got, want)
	}
	if got, want := cfg.Paginate, 16; got != want {
		t.Errorf("Paginate = %d, want %d", got, want)
	}
	// paginate_path is no longer read (collection names map to URLs by
	// convention); it must be tolerated and survive in Raw.
	if _, ok := cfg.Raw["paginate_path"]; !ok {
		t.Error("Raw missing paginate_path key")
	}
	if len(cfg.Exclude) != 1 || cfg.Exclude[0] != "README.md" {
		t.Errorf("Exclude = %v, want [README.md]", cfg.Exclude)
	}
	// Unknown / informational keys must survive in Raw (site.* lookups).
	if _, ok := cfg.Raw["plugins"]; !ok {
		t.Error("Raw missing plugins key")
	}
}

func TestLoad_MissingFile(t *testing.T) {
	if _, err := Load("testdata/nope.yml"); err == nil {
		t.Fatal("Load(missing) = nil error, want error")
	}
}
