# AGENTS.md — working agreement for agents in this repo

You are working on **shelve**, a Go static-site generator whose single
acceptance test is building oneday.comesfrom.space from its Jekyll sources.
Before writing code, read — in this order — this file,
`docs/requirements.md`, `docs/jelly-surface.md`, and (for build work)
`docs/architecture.md`.

## Ground rules

1. **The site is the spec.** The reference site's source is
   `../oneday.comesfrom.space` — read-only input, never modify it. If a
   requirement is ambiguous, the Jekyll oracle build (`make oracle` →
   `../oneday.comesfrom.space/_site`) decides.
2. **The subset is closed.** Implement only what `docs/jelly-surface.md`
   lists. When the site gains a new construct, extend
   `docs/jelly-surface.md` first, then implement. Do not build
   general-purpose Jekyll.
3. **Never hand-write concrete post URLs.** Post URLs contain the date as
   separate path segments (pattern: `/:categories/:year/:month/:day/
   :basename.html`). A model working in this repo has a demonstrated,
   reproducible failure mode of "remembering" those URLs with the wrong
   separators — even when shown the correct output (byte-level evidence:
   `docs/experiments/url-separators/`). Concrete URLs must be **generated
   from the oracle** (`find _site …`), brought into files by script where
   possible, and verified with `scripts/verify-urls.sh` (`make check`)
   before committing. This rule exists because of observed model behaviour,
   not style preference.
4. **Oracle-diff is the test.** Every milestone gate is defined in
   `docs/architecture.md §Milestones`. A feature is done when the oracle
   diff passes its gate — not when it "looks right".
5. **Stdlib first.** New dependencies only with a justification in the
   commit message (allowed set: goldmark, fsnotify — NFR-1). YAML is
   hand-rolled for the closed subset (`internal/yamlite`), like Liquid —
   deliberately not a library dependency.
6. **Deterministic output.** Sort before any template iteration; identical
   inputs must produce identical bytes (except `site.time`).
7. **Errors name files.** Any build failure must identify the source file
   (and the template position where feasible).
8. **Both platforms.** Linux (GitHub Actions ubuntu-latest) and macOS are
   first-class. `CGO_ENABLED=0` everywhere — the binary must stay static
   (it runs on a Linux host for the GitHub Pages deploy).

## Commands

```sh
make build     # static binary into bin/shelve
make test      # go test ./...
make run       # shelve serve against the real site, :4000 (live rebuild)
make oracle    # rebuild the Jekyll reference output (ground truth)
make check     # scripts/verify-urls.sh — documented paths vs oracle
make diffcheck # build + semantic diff of output vs the oracle (THE gate)
```

## Definition of done for any change

- code + tests
- `make build`, `make test`, `make check` pass
- if it touches rendered output: `make diffcheck` (semantic diff vs the
  oracle, `scripts/diffcheck.py`) shows no new mismatches
- if it changes rendering behaviour: keep the pipeline regression baseline
  green (`go test ./internal/pipeline/ -run TestBuildRegressionSite`); for an
  intended change regenerate with `-regressgen` and review the golden diff
- if it changes the supported subset: `docs/jelly-surface.md` updated
- the commit message says which milestone / FR it advances

## Do not

- modify `../oneday.comesfrom.space` (it is the oracle source) — **except**
  the GitHub Pages deploy workflow, which lives there by design (FR-14/M5);
  never touch its site content or Jekyll files
- add RSS/feed generation (explicitly out of scope — owner decision
  2026-11-28)
- commit generated `_site/` output or `bin/`
- "fix" the site's Jekyll files to work around a shelve gap — close the
  gap in shelve instead
