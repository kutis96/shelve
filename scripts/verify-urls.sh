#!/bin/sh
# verify-urls.sh — check that every concrete output path documented in this
# repo actually exists in the Jekyll oracle build.
#
# Why this script exists: models (including the one that scaffolded this
# repo) have a demonstrated, reproducible tendency to "remember" post URLs
# with the wrong separator between the year/month/day segments — even when
# shown the correct output. Byte-level evidence: docs/experiments/url-separators/.
# Concrete post URLs must therefore be generated from the oracle and
# verified here, never hand-typed. See AGENTS.md §Ground rules, rule 3.
#
# Usage:
#   scripts/verify-urls.sh [oracle-site-root]
#
# Default oracle: ../oneday.comesfrom.space/_site  (build it: make oracle)
#
# Scope: tokens ending in .html that contain at least one path separator
# (slash-less names like "404.html" are trivially safe and skipped;
# pattern tokens containing ':' are excluded by the character class).
# Tokens starting with an underscore are SOURCE paths (_includes, _layouts,
# _posts) referenced in prose — they are never emitted to the output tree,
# so they are excluded here.

set -u

ORACLE="${1:-../oneday.comesfrom.space/_site}"
if [ ! -d "$ORACLE" ]; then
  echo "oracle not found at $ORACLE — build it first (make oracle)" >&2
  exit 2
fi

FILES=$(ls docs/*.md docs/experiments/*.md AGENTS.md README.md 2>/dev/null)

checked=0
missing=0
for url in $(grep -hoE '[A-Za-z0-9_-]+(/[A-Za-z0-9_-]+)+\.html' $FILES | sed 's|^/||' | grep -vE '^_' | sort -u); do
  checked=$((checked + 1))
  if [ -e "$ORACLE/$url" ]; then
    echo "OK   $url"
  else
    echo "MISS $url"
    missing=$((missing + 1))
  fi
done

echo
echo "checked=$checked missing=$missing"
[ "$missing" -eq 0 ] || exit 1
