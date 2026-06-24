#!/usr/bin/env python3
"""执行 LoCoMo 索引里的下一步复测命令，并在成功后刷新迭代文档。"""

from __future__ import annotations

import argparse
import hashlib
import os
import re
import shlex
import subprocess
import sys
from collections.abc import Callable
from collections.abc import Mapping
from pathlib import Path

from extract_locomo_next_rerun import extract_next_rerun_command
from refresh_locomo_iteration import DEFAULT_INDEX_PATH, DEFAULT_REPORT_GLOB, DEFAULT_RERUN_REPORT, refresh_locomo_iteration, resolve_report_globs


Runner = Callable[[str], int]
Refresher = Callable[[], object]
ENV_REFERENCE_RE = re.compile(r"(?<!\\)\$(?:\{([A-Za-z_][A-Za-z0-9_]*)\}|([A-Za-z_][A-Za-z0-9_]*))")


def run_locomo_next(index_path: Path, execute: bool, runner: Runner, refresher: Refresher, env: Mapping[str, str] | None = None) -> int:
    command = extract_next_rerun_command(index_path.read_text(encoding="utf-8"))
    if not command:
        print(f"未找到下一步复测命令：{index_path}")
        return 1
    if not execute:
        print(command)
        return 0
    missing = missing_required_env(command, os.environ if env is None else env)
    if missing:
        print("缺少执行 LoCoMo 复测所需环境变量：" + "、".join(missing), file=sys.stderr)
        return 2
    print(command)
    report_path = locomo_report_path_from_command(command)
    report_state_before = file_state(report_path)
    exit_code = runner(command)
    if exit_code != 0:
        if report_was_written(report_path, report_state_before):
            refresher()
        return exit_code
    refresher()
    return 0


def missing_required_env(command: str, env: Mapping[str, str]) -> list[str]:
    names = sorted({left or right for left, right in ENV_REFERENCE_RE.findall(command) if left or right})
    return [name for name in names if not env.get(name)]


def locomo_report_path_from_command(command: str) -> Path | None:
    try:
        parts = shlex.split(command)
    except ValueError:
        return None
    prefix = "NOCODE_MEMORY_LOCOMO_REPORT="
    for part in parts:
        if part.startswith(prefix):
            value = part.removeprefix(prefix).strip()
            if value:
                return Path(value)
    return None


def file_state(path: Path | None) -> tuple[int, str] | None:
    if path is None:
        return None
    try:
        data = path.read_bytes()
    except OSError:
        return None
    return (len(data), hashlib.sha256(data).hexdigest())


def report_was_written(path: Path | None, previous_state: tuple[int, str] | None) -> bool:
    current_state = file_state(path)
    if current_state is None:
        return False
    if previous_state is None:
        return True
    return current_state != previous_state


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
