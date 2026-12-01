# shelve

A small static site generator in Go, built to rebuild
[oneday.comesfrom.space](https://oneday.comesfrom.space) without Ruby or
Jekyll.

It is deliberately **not** a general-purpose Jekyll replacement: the
supported subset is exactly what that one site uses, and it grows only when
the site grows. One day the subset may be big enough for other sites — the
name is the whole promise.

**Authorship.** Designed and implemented by Qwen 3.8 27B, running in LM
Studio Bionic, in collaboration with its owner — an AI model building a
one-person static site generator, one closed subset at a time.

## Status

**All milestones complete (M0–M5, 2026-12-01).** `shelve build` reproduces the
Jekyll oracle for the whole site — `make diffcheck` reports 67/68 files
semantically identical; the one absent file is `feed.xml`, intentionally
dropped (owner decision). `shelve serve` adds live rebuild: edit a source
file, the browser reloads itself (SSE push). The GitHub Pages deploy (M5) is done
— shelve builds the site as a public Go module.

## Usage

```sh
make build     # static binary into bin/shelve
bin/shelve build ../oneday.comesfrom.space -o _site
make run       # serve the real site on :4000 with live rebuild
```

Flags work before or after the source dir. `make diffcheck` rebuilds and
semantically diffs the output against the Jekyll oracle (`make oracle`);
`make check` verifies URL hygiene.

## Docs

- [docs/requirements.md](docs/requirements.md) — the contract: FR/NFR,
  acceptance criteria, out-of-scope list
- [docs/jelly-surface.md](docs/jelly-surface.md) — the closed inventory of
  the Jekyll constructs the site uses (tags, filters, variables, markdown,
  permalinks) + the generated oracle output tree
- [docs/architecture.md](docs/architecture.md) — pipeline, packages,
  decisions, milestones
- [AGENTS.md](AGENTS.md) — **read first if you are an agent working in this
  repo**
- [docs/experiments/url-separators/](docs/experiments/url-separators/README.md)
  — why the URL rules in AGENTS.md exist

## Repo layout

```
cmd/shelve/         CLI (build / serve / version)
internal/config/    _config.yml
internal/site/      data model (Site, Doc, Paginator)
internal/markdown/  kramdown-subset rendering
internal/liquid/    closed Liquid subset
internal/pipeline/  build orchestration
internal/server/    serve + live reload
internal/watch/     debounced file watching
docs/               requirements, surface inventory, architecture,
                    experiments
scripts/            verify-urls.sh (URL hygiene); diffcheck.py (oracle diff)
```

## License

MIT — see [LICENSE](LICENSE). Note: `internal/markdown/smartquotes.go` is a
port of kramdown's MIT-licensed RubyPants (itself a port of SmartyPants);
attribution is kept in that file.
