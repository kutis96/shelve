// Package config loads and validates _config.yml.
//
// Only the keys actually used by oneday.comesfrom.space are modeled (see
// docs/jelly-surface.md §Config and docs/requirements.md §FR-2). Unknown
// keys must be tolerated: the config file may gain keys as the site grows,
// and shelve must not break on them.
package config

import "errors"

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

	// Pagination — jekyll-paginate semantics (FR-9).
	Paginate     int
	PaginatePath string

	// Exclude lists source paths that must not be processed or copied.
	Exclude []string

	// Raw holds every parsed key verbatim (site.* template lookups).
	Raw map[string]any
}

// Load reads and parses the config file at path (a _config.yml).
//
// Not implemented yet — see docs/architecture.md §Milestones.
func Load(path string) (*Config, error) {
	return nil, errors.New("config.Load: not implemented yet (scaffold)")
}
