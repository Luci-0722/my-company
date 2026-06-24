#!/usr/bin/env python3
"""刷新 LoCoMo 失败清单、主索引，并输出下一步复测命令。"""

from __future__ import annotations

import argparse
import glob
import re
import sys
from pathlib import Path

from compare_locomo_reports import parse_report, render_failure_backlog, render_full_eval_command
from extract_locomo_next_rerun import extract_next_rerun_command
from index_locomo_reports import filter_reports_by_completed_min_total, is_locomo_eval_report_path, render_index, report_sort_key, report_status


DEFAULT_REPORT_GLOB = "docs/memory-evaluation/locomo-*.md"
DEFAULT_INDEX_PATH = Path("docs/memory-evaluation/locomo-index.md")
DEFAULT_RERUN_REPORT = Path("docs/memory-evaluation/locomo-rerun-failures.md")


def refresh_locomo_iteration(
    report_paths: list[Path],
    completed_min_total: int,
    failure_report: Path | None,
    rerun_report: Path,
    index_path: Path,
) -> str:
    report_paths = sorted(report_paths, key=lambda path: report_sort_key(str(path)))
    reports = filter_reports_by_completed_min_total([parse_report(path) for path in report_paths], completed_min_total)
    latest = latest_completed_report(reports)
    if latest is None:
        raise ValueError("没有找到符合题数阈值的完成报告。")

    if failure_report is None:
        failure_report = latest.path.with_name(f"{latest.path.stem}-failures.md")
    failure_report.parent.mkdir(parents=True, exist_ok=True)
    failure_report.write_text(render_failure_backlog(latest, str(rerun_report)), encoding="utf-8")

    index_path.parent.mkdir(parents=True, exist_ok=True)
    index_markdown = render_index(reports, [failure_report])
    command = extract_next_rerun_command(index_markdown)
    if not command:
        command = render_next_full_eval_command(latest)
        index_markdown = append_next_full_eval_command(index_markdown, command)
    index_path.write_text(index_markdown, encoding="utf-8")

    return command


def latest_completed_report(reports) -> object | None:
    completed = [report for report in reports if report_status(report) == "完成"]
    if completed:
        return completed[-1]
    completed_reruns = [report for report in reports if report_status(report) == "复测完成"]
    if completed_reruns:
        return completed_reruns[-1]
    return None


def render_next_full_eval_command(report) -> str:
    return render_full_eval_command(report, str(next_round_report_path(report.path)))


def next_round_report_path(path: Path) -> Path:
    match = re.match(r"^(.*locomo-round-)(\d+)(\.md)$", str(path))
    if not match:
        return path.with_name("locomo-round-next.md")
    prefix, number, suffix = match.groups()
    return Path(f"{prefix}{int(number) + 1:0{len(number)}d}{suffix}")


def append_next_full_eval_command(index_markdown: str, command: str) -> str:
    return index_markdown.rstrip() + "\n\n### 下一步推荐主评测命令\n\n```bash\n" + command + "\n```\n"


def resolve_report_globs(patterns: list[str]) -> list[Path]:
    paths: list[Path] = []
    seen: set[Path] = set()
    for pattern in patterns:
        for match in sorted(glob.glob(pattern), key=report_sort_key):
            path = Path(match)
            if path in seen or path.suffix.lower() != ".md":
                continue
            if not is_locomo_eval_report_path(path):
                continue
            seen.add(path)
            paths.append(path)
    return paths


def main() -> int:
    parser = argparse.ArgumentParser(description="刷新 LoCoMo 失败清单、主索引，并输出下一步复测命令。")
    parser.add_argument("reports", type=Path, nargs="*", help="显式 LoCoMo 评测报告路径；不填则使用 --report-glob。")
    parser.add_argument("--report-glob", action="append", default=[], help="按 glob 查找 LoCoMo 评测报告。")
    parser.add_argument("--completed-min-total", type=int, default=100, help="完成报告至少包含多少题才进入主迭代索引。")
    parser.add_argument("--failure-report", type=Path, help="失败清单输出路径；不填则按最新完成报告名派生。")
    parser.add_argument("--rerun-report", type=Path, default=DEFAULT_RERUN_REPORT, help="失败清单中复测命令的报告输出路径。")
    parser.add_argument("--index", type=Path, default=DEFAULT_INDEX_PATH, help="LoCoMo 主索引输出路径。")
    args = parser.parse_args()

    report_paths = list(args.reports)
    if not report_paths:
        report_paths = resolve_report_globs(args.report_glob or [DEFAULT_REPORT_GLOB])
    if not report_paths:
        parser.error("没有找到 LoCoMo 评测报告。")

    try:
        command = refresh_locomo_iteration(
            report_paths=report_paths,
            completed_min_total=args.completed_min_total,
            failure_report=args.failure_report,
            rerun_report=args.rerun_report,
            index_path=args.index,
        )
    except ValueError as error:
        print(str(error), file=sys.stderr)
        return 1
    if command:
        print(command)
    else:
        print("当前失败清单没有剩余分类复测命令；可以进入下一轮主评测。")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
