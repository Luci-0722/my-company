#!/usr/bin/env python3
"""从 LoCoMo 评测索引中提取下一步推荐评测命令。"""

from __future__ import annotations

import argparse
import sys
from pathlib import Path


HEADINGS = ("### 下一步推荐复测命令", "### 下一步推荐主评测命令")


def extract_next_rerun_command(markdown: str) -> str:
    lines = markdown.splitlines()
    for index, line in enumerate(lines):
        if line.strip() not in HEADINGS:
            continue
        fence_start = find_bash_fence(lines, index + 1)
        if fence_start < 0:
            return ""
        return collect_fenced_block(lines, fence_start)
    return ""


def find_bash_fence(lines: list[str], start: int) -> int:
    for index in range(start, len(lines)):
        if lines[index].strip() == "```bash":
            return index + 1
    return -1


def collect_fenced_block(lines: list[str], start: int) -> str:
    command_lines: list[str] = []
    for index in range(start, len(lines)):
        if lines[index].strip() == "```":
            return "\n".join(command_lines).strip()
        command_lines.append(lines[index])
    return ""


def main() -> int:
    parser = argparse.ArgumentParser(description="从 LoCoMo 评测索引中提取下一步推荐评测命令。")
    parser.add_argument(
        "index",
        nargs="?",
        type=Path,
        default=Path("docs/memory-evaluation/locomo-index.md"),
        help="LoCoMo 评测索引 Markdown 路径。",
    )
    args = parser.parse_args()

    command = extract_next_rerun_command(args.index.read_text(encoding="utf-8"))
    if not command:
        print(f"未找到下一步推荐评测命令代码块：{args.index}", file=sys.stderr)
        return 1
    print(command)
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
