#!/usr/bin/env python3
"""汇总多份 LoCoMo Markdown 评测报告，生成便于纵向比较的指标表。"""

from __future__ import annotations

import argparse
from pathlib import Path

from compare_locomo_reports import Report, parse_report


CATEGORY_COLUMNS = ("multi-hop", "open-domain", "single-hop", "temporal")
TARGET_PERCENT = 100.0
OVERVIEW_COLUMNS = (
    ("run_id", "run_id"),
    ("git_commit", "git_commit"),
    ("dataset_sha256", "dataset_sha256"),
    ("运行错误", "错误"),
    ("平均总耗时", "平均总耗时"),
)


def render_index(reports: list[Report]) -> str:
    lines = [
        "# LoCoMo 评测索引",
        "",
        "| 报告 | 状态 | 总体准确率 | 较上一完成报告 | run_id | git_commit | dataset_sha256 | 错误 | 平均总耗时 | multi-hop | open-domain | single-hop | temporal |",
        "| --- | --- | ---: | ---: | --- | --- | --- | ---: | ---: | ---: | ---: | ---: | ---: |",
    ]
    previous_completed: Report | None = None
    for report in reports:
        lines.append(render_report_row(report, previous_completed))
        if report_status(report) == "完成":
            previous_completed = report
    lines.extend(render_focus_section(previous_completed))
    return "\n".join(lines).rstrip() + "\n"


def render_report_row(report: Report, previous_completed: Report | None = None) -> str:
    values = [
        str(report.path),
        report_status(report),
        format_ratio(report.passed, report.total, report.percent),
        format_delta(report, previous_completed),
    ]
    for key, _title in OVERVIEW_COLUMNS:
        value = report.overview.get(key, "-")
        if key == "dataset_sha256" and value != "-":
            value = value[:12]
        values.append(value)
    for category in CATEGORY_COLUMNS:
        values.append(format_category(report, previous_completed, category))
    return "| " + " | ".join(escape_table_cell(value) for value in values) + " |"


def report_status(report: Report) -> str:
    notes = report.overview.get("备注", "")
    if "模型预检失败" in notes:
        return "预检失败"
    if report.total == 0:
        return "无结果"
    return "完成"


def render_focus_section(report: Report | None) -> list[str]:
    if report is None:
        return ["", "## 当前优化焦点", "", "- 暂无完成状态的评测报告。"]
    focus = lowest_category(report)
    lines = [
        "",
        "## 当前优化焦点",
        "",
        f"- 最新完成报告：{report.path}",
        f"- 总体差距：{TARGET_PERCENT - report.percent:.2f}pp 到 {TARGET_PERCENT:.0f}%",
    ]
    if focus is None:
        lines.append("- 最低分类：暂无分类统计")
    else:
        category, passed, total, percent = focus
        lines.append(f"- 最低分类：{category}，{format_ratio(passed, total, percent)}，差距 {TARGET_PERCENT - percent:.2f}pp")
    return lines


def lowest_category(report: Report) -> tuple[str, int, int, float] | None:
    candidates = []
    for category in CATEGORY_COLUMNS:
        if category in report.categories:
            passed, total, percent = report.categories[category]
            candidates.append((percent, category, passed, total))
    if not candidates:
        return None
    percent, category, passed, total = min(candidates)
    return category, passed, total, percent


def format_delta(report: Report, previous_completed: Report | None) -> str:
    if report_status(report) != "完成" or previous_completed is None:
        return "-"
    return f"{report.percent - previous_completed.percent:+.2f}pp"


def format_ratio(passed: int, total: int, percent: float) -> str:
    return f"{passed}/{total} {percent:.2f}%"


def format_category(report: Report, previous_completed: Report | None, category: str) -> str:
    if category not in report.categories:
        return "-"
    passed, total, percent = report.categories[category]
    return format_ratio(passed, total, percent) + format_category_delta(report, previous_completed, category, percent)


def format_category_delta(report: Report, previous_completed: Report | None, category: str, percent: float) -> str:
    if report_status(report) != "完成" or previous_completed is None:
        return ""
    if category not in previous_completed.categories:
        return ""
    _, _, previous_percent = previous_completed.categories[category]
    return f" ({percent - previous_percent:+.2f}pp)"


def escape_table_cell(value: object) -> str:
    return str(value).replace("|", "\\|")


def main() -> int:
    parser = argparse.ArgumentParser(description="汇总多份 LoCoMo Markdown 评测报告。")
    parser.add_argument("reports", type=Path, nargs="+", help="LoCoMo Markdown 评测报告路径")
    parser.add_argument("-o", "--output", type=Path, help="输出 Markdown 文件路径；不填则输出到 stdout")
    args = parser.parse_args()

    output = render_index([parse_report(path) for path in args.reports])
    if args.output:
        args.output.parent.mkdir(parents=True, exist_ok=True)
        args.output.write_text(output, encoding="utf-8")
    else:
        print(output, end="")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
