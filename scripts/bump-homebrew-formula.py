#!/usr/bin/env python3
"""Rewrite version and darwin url/sha256 in the Homebrew formula from a release's SHA256SUMS.

usage: bump-homebrew-formula.py TAG SHA256SUMS FORMULA   (rewrites FORMULA in place)
       bump-homebrew-formula.py --self-check             (v0.6.0 must reproduce the fixture formula)
"""
import pathlib
import re
import sys

REPO_URL = "https://github.com/Citadel-Inc/citadel-cli/releases/download"
FIXTURES = pathlib.Path(__file__).parent / "testdata" / "homebrew"


def bump(tag: str, sums_text: str, text: str) -> str:
    sums = {}
    for line in sums_text.splitlines():
        parts = line.split()
        if len(parts) >= 2:
            sums[parts[1].lstrip("*")] = parts[0]

    text, n = re.subn(
        r'(?m)^(\s*version\s+")[^"]+("\s*)$',
        lambda m: m.group(1) + tag.removeprefix("v") + m.group(2),
        text,
        count=1,
    )
    if n != 1:
        raise SystemExit("failed to rewrite version")

    for arch in ("arm64", "amd64"):
        name = f"citadel-cli_{tag}_darwin_{arch}.tar.gz"
        digest = sums.get(name)
        if not digest:
            raise SystemExit(f"missing {name} in SHA256SUMS")
        url = f"{REPO_URL}/{tag}/{name}"
        text, n = re.subn(
            rf'(url\s+")[^"]*darwin_{arch}[^"]*("\s*\n\s*sha256\s+")[0-9a-fA-F]+(")',
            lambda m: m.group(1) + url + m.group(2) + digest + m.group(3),
            text,
            count=1,
        )
        if n != 1:
            raise SystemExit(f"failed to rewrite darwin {arch} url/sha256")
    return text


def main(argv: list[str]) -> int:
    if argv == ["--self-check"]:
        formula = (FIXTURES / "citadel-cli.rb").read_text()
        out = bump("v0.6.0", (FIXTURES / "SHA256SUMS").read_text(), formula)
        if out != formula:
            print("self-check FAILED: v0.6.0 output differs from the fixture formula", file=sys.stderr)
            return 1
        print("self-check ok: v0.6.0 reproduces the fixture formula")
        return 0
    if len(argv) != 3:
        print(__doc__, file=sys.stderr)
        return 2
    tag, sums, formula = argv
    path = pathlib.Path(formula)
    path.write_text(bump(tag, pathlib.Path(sums).read_text(), path.read_text()))
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
