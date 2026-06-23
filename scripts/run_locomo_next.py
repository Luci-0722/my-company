#!/usr/bin/env python3
"""执行 LoCoMo 索引里的下一步复测命令，并在成功后刷新迭代文档。"""

from __future__ import annotations

import argparse
import subprocess
from collections.abc import Callable
from pathlib import Path

from extract_locomo_next_rerun import extract_next_rerun_command
from refresh_locomo_iteration import DEFAULT_INDEX_PATH, DEFAULT_REPORT_GLOB, DEFAULT_RERUN_REPORT, refresh_locomo_iteration, resolve_report_globs


Runner = Callable[[str], int]
Refresher = Callable[[], object]


def run_locomo_next(index_path: Path, execute: bool, runner: Runner, refresher: Refresher) -> int:
    command = extract_next_rerun_command(index_path.read_text(encoding="utf-8"))
    if not command:
        print(f"未找到下一步复测命令：{index_path}")
        return 1
    print(command)
    if not execute:
        return 0
    exit_code = runner(command)
    if exit_code != 0:
        return exit_code
    refresher()
    return 0


def shell_runner(command: str) -> int:
    return subprocess.run(command, shell=True, check=False).returncode


def refresh_current_iteration() -> None:
    refresh_locomo_iteration(
        report_paths=resolve_report_globs([DEFAULT_REPORT_GLOB]),
        completed_min_total=100,
        failure_report=None,
        rerun_report=DEFAULT_RERUN_REPORT,
        index_path=DEFAULT_INDEX_PATH,
    )


def main() -> int:
    parser = argparse.ArgumentParser(description="执行 LoCoMo 索引里的下一步复测命令；默认只打印，不执行。")
    parser.add_argument("--index", type=Path, default=DEFAULT_INDEX_PATH, help="LoCoMo 主索引路径。")
    parser.add_argument("--execute", action="store_true", help="真正执行复测命令；不传则只打印命令。")
    args = parser.parse_args()
    return run_locomo_next(args.index, args.execute, shell_runner, refresh_current_iteration)


if __name__ == "__main__":
    raise SystemExit(main())
