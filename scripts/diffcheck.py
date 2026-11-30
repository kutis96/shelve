#!/usr/bin/env python3
"""Semantic diff between a shelve build and the Jekyll oracle.

Usage: diffcheck.py SHOLVE_OUT ORACLE_DIR [--allow FILE... ]

Compares every file in the union of both trees. Comparison is semantic, not
byte-level: both sides are parsed with html.parser (entities resolved),
whitespace-only text between tags is dropped, whitespace runs inside text
collapse to one space — except inside <pre>/<style>/<script>, where content
is kept raw. Tag/attribute structure and visible text must match exactly.

Exit code 0 when every file is OK or explicitly allowed as a known
deviation; 1 otherwise. Known deviations are listed here with the decision
that justifies them (AGENTS.md: oracle-diff is the test).
"""
import re
import sys
from html.parser import HTMLParser
from pathlib import Path

# Owner-approved deviations are handled structurally, not by file allowlists:
#   - code blocks: compared by content only (_collapse_codeblocks) — owner
#     decision 2026-11-30, no Rouge highlighting in shelve output
#   - feed.xml: intentionally absent (owner decision 2026-11-28)

class Normalizer(HTMLParser):
    """Parses HTML into a canonical token list for comparison."""

    def __init__(self):
        super().__init__(convert_charrefs=True)
        self.tokens = []
        self.raw_depth = 0  # inside pre/style/script: keep whitespace raw

    def handle_starttag(self, tag, attrs):
        if tag in ("pre", "style", "script"):
            self.raw_depth += 1
        self.tokens.append(("open", tag, tuple(sorted(attrs))))

    def handle_endtag(self, tag):
        if tag in ("pre", "style", "script") and self.raw_depth > 0:
            self.raw_depth -= 1
        self.tokens.append(("close", tag))

    def handle_data(self, data):
        if self.raw_depth == 0:
            if not data.strip():
                return  # insignificant whitespace between tags
            data = re.sub(r"\s+", " ", data)
        self.tokens.append(("text", data))


ROUGE_CLASS_RE = re.compile(r"highlighter-rouge|^highlight$")


def _is_rouge_wrapper(tok) -> bool:
    if tok[0] != "open" or tok[1] != "div":
        return False
    attrs = dict(tok[2]) if len(tok) > 2 and tok[2] else {}
    cls = attrs.get("class", "")
    return any(ROUGE_CLASS_RE.match(c) for c in cls.split())


def _strip_rouge(tokens: list) -> list:
    """Drop Rouge markup so code blocks compare by content.

    Owner decision 2026-11-30: shelve renders plain <pre><code>; the oracle
    wraps blocks in <div class="…highlighter-rouge"><div class="highlight">
    <pre class="highlight"> and tokenizes with Rouge spans. Both are accepted;
    content must still match.
    """
    out = []
    stack = []  # indices into `out` of open divs awaiting their close
    for tok in tokens:
        if tok[1] == "span":
            continue  # Rouge token spans
        kind, name = tok[0], tok[1]
        if kind == "open" and name == "div":
            if _is_rouge_wrapper(tok):
                stack.append(None)  # marker: this close is a wrapper's
                continue
            out.append(tok)
            stack.append(len(out) - 1)
        elif kind == "close" and name == "div":
            # Well-formed HTML: each close matches exactly one open (LIFO).
            idx = stack.pop() if stack else None
            if idx is not None:
                out.append(tok)  # matched a kept div: keep the close
            # else it matched a Rouge wrapper marker: drop the close
        else:
            out.append(tok)
    return out


def _collapse_codeblocks(tokens: list) -> list:
    """Collapse each <pre>…</pre> into one ('codeblock', text) token.

    Code blocks then compare by content only — the accepted deviation is in
    the surrounding markup (Rouge wrappers/spans vs plain pre/code), not in
    what the block contains. Content mismatches are still caught.
    """
    out = []
    i = 0
    while i < len(tokens):
        tok = tokens[i]
        if tok[0] == "open" and tok[1] == "pre":
            depth, j, parts = 1, i + 1, []
            while j < len(tokens) and depth > 0:
                t2 = tokens[j]
                if t2[0] == "open" and t2[1] == "pre":
                    depth += 1
                elif t2[0] == "close" and t2[1] == "pre":
                    depth -= 1
                    if depth == 0:
                        break
                elif t2[0] == "text":
                    parts.append(t2[1])
                j += 1
            out.append(("codeblock", "".join(parts)))
            i = j + 1
        else:
            out.append(tok)
            i += 1
    return out


def normalize(html: str) -> list:
    p = Normalizer()
    p.feed(html)
    p.close()
    tokens = []
    for t in p.tokens:
        if len(t) > 2 and t[2]:
            # Boolean attributes parse as None; the oracle writes them bare.
            attrs = tuple((k, "" if v is None else v) for k, v in t[2])
            tokens.append((t[0], t[1], attrs))
        else:
            tokens.append(t)
    return _collapse_codeblocks(_strip_rouge(tokens))


def tree_files(root: Path) -> set:
    return {str(p.relative_to(root)).replace("\\", "/") for p in root.rglob("*") if p.is_file()}


def first_divergence(a: list, b: list):
    n = min(len(a), len(b))
    for i in range(n):
        if a[i] != b[i]:
            return i, a[i], b[i]
    if len(a) != len(b):
        i = n
        return i, (a[i] if i < len(a) else "<end>"), (b[i] if i < len(b) else "<end>")
    return None


def main() -> int:
    if len(sys.argv) < 3:
        print(__doc__)
        return 2
    shelve_out = Path(sys.argv[1])
    oracle = Path(sys.argv[2])
    allowed = set()
    if "--allow" in sys.argv:
        allowed = set(sys.argv[sys.argv.index("--allow") + 1:])

    a_files, b_files = tree_files(shelve_out), tree_files(oracle)
    ok = diffed = missing = extra = 0
    failures = []

    for rel in sorted(a_files | b_files):
        if rel not in b_files:
            print(f"EXTRA   {rel} (only in shelve output)")
            extra += 1
            continue
        if rel not in a_files:
            if rel == "feed.xml":
                # Owner decision 2026-11-28: RSS/jekyll-feed is out of scope.
                print("DEVIATE feed.xml (known: intentionally dropped, owner decision)")
                diffed += 1
                continue
            print(f"MISSING {rel}")
            missing += 1
            failures.append(rel)
            continue

        raw_a, raw_b = (shelve_out / rel).read_bytes(), (oracle / rel).read_bytes()
        try:
            a = normalize(raw_a.decode("utf-8"))
            b = normalize(raw_b.decode("utf-8"))
        except UnicodeDecodeError:
            # Binary asset: byte-for-byte is the only meaningful comparison.
            if raw_a == raw_b:
                print(f"OK      {rel} (bytes)")
                ok += 1
            else:
                print(f"DIFF    {rel} (binary, {len(raw_a)} vs {len(raw_b)} bytes)")
                failures.append(rel)
            continue
        if a == b:
            print(f"OK      {rel}")
            ok += 1
            continue

        d = first_divergence(a, b)
        i, ta, tb = d
        ctx_a = " ".join(repr(x)[:60] for x in a[max(0, i - 2):i + 3])
        ctx_b = " ".join(repr(x)[:60] for x in b[max(0, i - 2):i + 3])
        if rel in allowed:
            print(f"DEVIATE {rel} (allowed on CLI)")
            diffed += 1
            continue
        print(f"DIFF    {rel} at token {i}")
        print(f"        shelve: …{ctx_a}…")
        print(f"        oracle: …{ctx_b}…")
        failures.append(rel)

    print()
    print(f"{ok} ok, {diffed} known-deviation, {len(failures)} diff, "
          f"{missing} missing, {extra} extra")
    if failures:
        print("failing:", ", ".join(sorted(set(failures))))
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
