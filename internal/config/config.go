// Package config loads and validates _config.yml.
//
// Only the keys actually used by oneday.comesfrom.space are modeled (see
// docs/jelly-surface.md §Config and docs/requirements.md §FR-2). Unknown
// keys must be tolerated: the config file may gain keys as the site grows,
// and shelve must not break on them.
package config

import (
	"fmt"
	"os"

	"github.com/kutis96/shelve/internal/yamlite"
)

// Config is the subset of Jekyll configuration that shelve understands.
// Typed fields are the hot path; Raw is the escape hatch that makes any
// site.* value reachable from templates.
type Config struct {
	// Site identity (exposed as site.* in templates).
	Title       string
	Email       string
	Author      string
	Description string

	// URL construction. Both empty on this site; must work when empty
	// (templates do `prepend: site.baseurl`).
	BaseURL string // site.baseurl
	URL     string // site.url

	// GitHub username (informational on this site).
	GitHubUsername string

	// Timezone for site.time, e.g. "Europe/Prague". Best effort: if the
	// host lacks the zone, fall back to host-local (FR-11).
	Timezone string

	// ExcerptSeparator splits raw markdown into excerpt and content (FR-7).
	ExcerptSeparator string

	// Paginate is the posts-per-page size for all collections (FR-9); 0 or
	// absent disables pagination. Collection names map to URLs by convention
	// ("projects" → /projects/:num/), so no path config is needed.
	Paginate int

	// Exclude lists source paths that must not be processed or copied.
	Exclude []string

	// Raw holds every parsed key verbatim (site.* template lookups).
	Raw map[string]any
}

// Load reads and parses the config file at path (a _config.yml).
func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("config: reading %s: %w", path, err)
	}
	// yamlite.Parse never returns a nil map on success (it always yields the
	// top-level mapping), so no nil-guard is needed here.
	raw, err := yamlite.Parse(data)
	if err != nil {
		return nil, fmt.Errorf("config: parsing %s: %w", path, err)
	}

	cfg := &Config{Raw: raw}
	cfg.Title = stringOf(raw, "title")
	cfg.Email = stringOf(raw, "email")
	cfg.Author = stringOf(raw, "author")
	cfg.Description = stringOf(raw, "description")
	cfg.BaseURL = stringOf(raw, "baseurl")
	cfg.URL = stringOf(raw, "url")
	cfg.GitHubUsername = stringOf(raw, "github_username")
	cfg.Timezone = stringOf(raw, "timezone")
	cfg.ExcerptSeparator = stringOf(raw, "excerpt_separator")
	cfg.Paginate = intOf(raw, "paginate")
	if list, ok := raw["exclude"].([]any); ok {
		for _, v := range list {
			if s, ok := v.(string); ok {
				cfg.Exclude = append(cfg.Exclude, s)
			}
		}
	}
	return cfg, nil
}

func stringOf(m map[string]any, key string) string {
	if s, ok := m[key].(string); ok {
		return s
	}
	return ""
}

func intOf(m map[string]any, key string) int {
	if n, ok := m[key].(int); ok {
		return n
	}
	return 0
}
