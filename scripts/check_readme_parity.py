#!/usr/bin/env python3
"""Verify README.md and README.tr.md stay structurally in sync."""

from __future__ import annotations

import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
EN = ROOT / "README.md"
TR = ROOT / "README.tr.md"


def code_blocks(text: str) -> list[str]:
    return re.findall(r"```[^\n]*\n.*?```", text, re.DOTALL)


def heading_counts(text: str) -> tuple[int, int, int]:
    h1 = len(re.findall(r"^# ", text, re.MULTILINE))
    h2 = len(re.findall(r"^## ", text, re.MULTILINE))
    h3 = len(re.findall(r"^### ", text, re.MULTILINE))
    return h1, h2, h3


def main() -> int:
    en = EN.read_text(encoding="utf-8")
    tr = TR.read_text(encoding="utf-8")

    errors: list[str] = []
    if "README.tr.md" not in en:
        errors.append("README.md must link to README.tr.md at the top")
    if "README.md" not in tr:
        errors.append("README.tr.md must link to README.md at the top")
    if heading_counts(en) != heading_counts(tr):
        errors.append(
            f"heading counts differ: en={heading_counts(en)} tr={heading_counts(tr)}"
        )

    en_blocks = code_blocks(en)
    tr_blocks = code_blocks(tr)
    if len(en_blocks) != len(tr_blocks):
        errors.append(
            f"code block counts differ: en={len(en_blocks)} tr={len(tr_blocks)}"
        )
    else:
        for index, (left, right) in enumerate(zip(en_blocks, tr_blocks)):
            if left != right:
                errors.append(f"code block #{index + 1} differs between README files")
                break

    if errors:
        for error in errors:
            print(f"README parity error: {error}", file=sys.stderr)
        return 1
    print(
        f"README parity OK: {len(en_blocks)} identical code blocks, headings={heading_counts(en)}"
    )
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
