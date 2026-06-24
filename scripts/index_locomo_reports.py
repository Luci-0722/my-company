#!/usr/bin/env python3
"""汇总多份 LoCoMo Markdown 评测报告，生成便于纵向比较的指标表。"""

from __future__ import annotations

import argparse
import glob
import re
from pathlib import Path

from compare_locomo_reports import Report, ReportItem, parse_report, render_failure_rerun_command_for_items


CATEGORY_COLUMNS = ("multi-hop", "open-domain", "single-hop", "temporal")
TARGET_PERCENT = 100.0
FAILURE_RERUN_MESSAGE_LIMIT = "0"
FAILURE_COUNT_RE = re.compile(r"^-\s*失败题数：\s*(\d+)\s*$")
FAILURE_REPORT_RE = re.compile(r"^-\s*报告：\s*(.+?)\s*$")
FAILURE_CATEGORY_RE = re.compile(r"^-\s*([^：]+)：\s*(\d+)\s*$")
FAILURE_PATTERN_ACTION_RE = re.compile(r"^\s*-\s*建议动作：\s*(.+?)\s*$")
FAILURE_ITEM_RE = re.compile(r"^-\s*([^/\n]+?)\s*/\s*([^/\n]+?)\s*/\s*(.+?)\s*$")
ROUND_REPORT_RE = re.compile(r"locomo-round-(\d+)\.md$")
OVERVIEW_COLUMNS = (
    ("run_id", "run_id"),
    ("git_commit", "git_commit"),
    ("dataset_sha256", "dataset_sha256"),
    ("运行错误", "错误"),
    ("平均总耗时", "平均总耗时"),
)


def render_index(reports: list[Report], failure_reports: list[Path] | None = None) -> str:
    lines = [
        "# LoCoMo 评测索引",
        "",
        "| 报告 | 状态 | 总体准确率 | 较上一完成报告 | run_id | git_commit | dataset_sha256 | 错误 | 平均总耗时 | multi-hop | open-domain | single-hop | temporal |",
        "| --- | --- | ---: | ---: | --- | --- | --- | ---: | ---: | ---: | ---: | ---: | ---: |",
    ]
    previous_completed: Report | None = None
    previous_primary_completed: Report | None = None
    for report in reports:
        comparison_report = previous_primary_completed if is_primary_completed_report(report) else previous_completed
        lines.append(render_report_row(report, comparison_report))
        if report_status(report) == "完成":
            previous_completed = report
            if is_primary_completed_report(report):
                previous_primary_completed = report
    lines.extend(render_runtime_issue_section(latest_preflight_failure(reports)))
    lines.extend(render_focus_section(previous_primary_completed))
    resolved_categories = resolved_rerun_categories(reports)
    resolved_items = resolved_rerun_items(reports)
    for failure_report in failure_reports or []:
        lines.extend(render_failure_focus_section(failure_report, resolved_categories, resolved_items))
    return "\n".join(lines).rstrip() + "\n"


def filter_reports_by_completed_min_total(reports: list[Report], min_total: int) -> list[Report]:
    if min_total <= 0:
        return reports
    return [report for report in reports if report_status(report) != "完成" or report.total >= min_total or is_rerun_report(report)]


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
    if is_rerun_report(report) and report.total > 0:
        return "复测完成"
    if report.total == 0:
        return "无结果"
    return "完成"


def is_rerun_report(report: Report) -> bool:
    return report.path.name.startswith("locomo-rerun-")


def is_primary_completed_report(report: Report) -> bool:
    return report_status(report) == "完成" and not is_rerun_report(report)


def latest_preflight_failure(reports: list[Report]) -> Report | None:
    for report in reversed(reports):
        if report_status(report) == "预检失败":
            return report
    return None


def render_runtime_issue_section(report: Report | None) -> list[str]:
    if report is None:
        return []
    lines = [
        "",
        "## 当前运行问题",
        "",
        f"- 最近预检失败：{report.path}",
        "- 性质：API 或模型配置问题，不计入 LoCoMo 准确率。",
    ]
    note = str(report.overview.get("备注", "")).strip()
    if note:
        lines.append(f"- 原因：{note}")
    return lines


def resolved_rerun_categories(reports: list[Report]) -> set[str]:
    resolved: set[str] = set()
    for report in reports:
        if report_status(report) != "复测完成" or report.total <= 0 or report.passed < report.total:
            continue
        category = rerun_report_category(report.path)
        if category:
            resolved.add(category)
    return resolved


def resolved_rerun_items(reports: list[Report]) -> set[tuple[str, str]]:
    resolved: set[tuple[str, str]] = set()
    for report in reports:
        if report_status(report) != "复测完成":
            continue
        for item in report.items.values():
            if item.passed:
                resolved.add(item.key)
    return resolved


def rerun_report_category(path: Path) -> str:
    name = path.name
    prefix = "locomo-rerun-failures-"
    suffix = path.suffix
    if not name.startswith(prefix) or not suffix:
        return ""
    return name[len(prefix) : -len(suffix)].strip()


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


def render_failure_focus_section(path: Path, resolved_categories: set[str] | None = None, resolved_items: set[tuple[str, str]] | None = None) -> list[str]:
    summary = parse_failure_report(path)
    resolved_categories = resolved_categories or set()
    resolved_items = resolved_items or set()
    lines = [
        "",
        "## 当前失败焦点",
        "",
        f"- 失败清单：{path}",
    ]
    if summary.get("source_report"):
        lines.append(f"- 来源报告：{summary['source_report']}")
    if summary.get("failure_count"):
        lines.append(f"- 失败题数：{summary['failure_count']}")
    patterns = summary.get("patterns", {})
    if isinstance(patterns, dict) and patterns:
        ordered_patterns = sorted(patterns.items(), key=lambda item: (-int(item[1]), str(item[0])))
        lines.append("- 失败模式：" + "，".join(f"{name} {count}" for name, count in ordered_patterns))
        actions = summary.get("pattern_actions", {})
        if isinstance(actions, dict):
            first_action = actions.get(ordered_patterns[0][0], "")
            if first_action:
                lines.append(f"- 首要建议动作：{first_action}")
    categories = summary.get("categories", {})
    if categories:
        items = summary.get("items", [])
        if isinstance(items, list) and items:
            active_items = [item for item in items if isinstance(item, ReportItem) and item.key not in resolved_items and item.category not in resolved_categories]
            item_actions = summary.get("item_actions", {})
            first_item_action = first_failure_item_action(active_items, item_actions if isinstance(item_actions, dict) else {})
            if first_item_action:
                lines.append(f"- 首要条目建议：{first_item_action}")
            active_categories = count_failure_items_by_category(active_items)
        else:
            active_items = []
            active_categories = {name: count for name, count in categories.items() if name not in resolved_categories}
        if resolved_categories:
            matched = sorted(name for name in resolved_categories if name in categories)
            if matched:
                lines.append("- 已通过复测分类：" + "，".join(matched))
        if resolved_items and isinstance(items, list) and items:
            matched_items = [item for item in items if isinstance(item, ReportItem) and item.key in resolved_items]
            if matched_items:
                lines.append(f"- 已通过复测题目：{len(matched_items)}")
        ordered_all = sorted(categories.items(), key=lambda item: (-item[1], item[0]))
        lines.append("- 失败分类：" + "，".join(f"{name} {count}" for name, count in ordered_all))
        ordered = sorted(active_categories.items(), key=lambda item: (-item[1], item[0]))
        if not ordered:
            lines.append("- 剩余失败分类：无")
            return lines
        name, count = ordered[0]
        lines.append(f"- 优先复测分类：{name}（{count} 题）")
        commands = summary.get("category_commands", {})
        if isinstance(commands, dict):
            command = ""
            if active_items:
                command = render_failure_rerun_command_for_items(
                    [item for item in active_items if item.category == name],
                    FAILURE_RERUN_MESSAGE_LIMIT,
                    str(summary.get("min_accuracy_percent", "100")),
                    str(summary.get("min_category_accuracy_percent", "100")),
                    rerun_report_path_for_category(commands, name),
                )
            else:
                command = commands.get(name)
            if command:
                lines.extend(["", "### 下一步推荐复测命令", "", "```bash", str(command), "```"])
    else:
        lines.append("- 失败分类：暂无分类统计")
    return lines


def count_failure_items_by_category(items: list[ReportItem]) -> dict[str, int]:
    counts: dict[str, int] = {}
    for item in items:
        counts[item.category or "unknown"] = counts.get(item.category or "unknown", 0) + 1
    return counts


def first_failure_item_action(items: list[ReportItem], actions: dict[object, object]) -> str:
    for item in items:
        action = str(actions.get(item.key, "")).strip()
        if action:
            return action
    return ""


def rerun_report_path_for_category(commands: dict[object, object], category: str) -> str:
    command = str(commands.get(category, ""))
    match = re.search(r"NOCODE_MEMORY_LOCOMO_REPORT=([^\\\s]+)", command)
    if match:
        return match.group(1)
    return f"docs/memory-evaluation/locomo-rerun-failures-{category}.md"


def parse_failure_report(path: Path) -> dict[str, object]:
    summary: dict[str, object] = {"categories": {}, "patterns": {}, "category_commands": {}, "items": [], "item_actions": {}}
    in_failure_patterns = False
    in_category_stats = False
    in_category_commands = False
    command_category = ""
    pattern_name = ""
    command_lines: list[str] = []
    in_command_block = False
    current_item_key: tuple[str, str] | None = None
    for line in path.read_text(encoding="utf-8").splitlines():
        if in_command_block:
            if line.strip() == "```":
                commands = summary["category_commands"]
                assert isinstance(commands, dict)
                commands[command_category] = "\n".join(command_lines).strip()
                command_category = ""
                command_lines = []
                in_command_block = False
            else:
                command_lines.append(line)
            continue
        if match := FAILURE_REPORT_RE.match(line):
            summary["source_report"] = match.group(1).strip()
            continue
        if match := FAILURE_COUNT_RE.match(line):
            summary["failure_count"] = int(match.group(1))
            continue
        if match := FAILURE_ITEM_RE.match(line):
            sample = match.group(1).strip()
            category = match.group(2).strip()
            question = match.group(3).strip()
            if sample and category and question:
                items = summary["items"]
                assert isinstance(items, list)
                current_item = ReportItem(
                    index=0,
                    sample=sample,
                    question=question,
                    category=category,
                    answer="",
                    evidence="",
                    judge=0,
                    reason="",
                    error="",
                )
                current_item_key = current_item.key
                items.append(current_item)
            continue
        if current_item_key is not None and line.startswith("  - 建议动作："):
            item_actions = summary["item_actions"]
            assert isinstance(item_actions, dict)
            item_actions[current_item_key] = line.split("：", 1)[1].strip()
            continue
        if line.strip() == "## 失败模式":
            current_item_key = None
            in_failure_patterns = True
            in_category_stats = False
            in_category_commands = False
            continue
        if line.strip() == "## 分类统计":
            current_item_key = None
            in_failure_patterns = False
            in_category_stats = True
            in_category_commands = False
            continue
        if line.strip() == "## 分类复测命令":
            current_item_key = None
            in_failure_patterns = False
            in_category_stats = False
            in_category_commands = True
            continue
        if in_failure_patterns and line.startswith("## "):
            in_failure_patterns = False
            continue
        if in_category_stats and line.startswith("## "):
            in_category_stats = False
            continue
        if in_category_commands and line.startswith("## "):
            in_category_commands = False
            continue
        if in_category_commands and line.startswith("### "):
            command_category = line.removeprefix("### ").strip()
            continue
        if in_category_commands and command_category and line.strip() == "```bash":
            command_lines = []
            in_command_block = True
            continue
        if in_failure_patterns:
            action_match = FAILURE_PATTERN_ACTION_RE.match(line)
            if action_match and pattern_name:
                actions = summary.setdefault("pattern_actions", {})
                assert isinstance(actions, dict)
                actions[pattern_name] = action_match.group(1).strip()
                continue
            match = FAILURE_CATEGORY_RE.match(line)
            if match:
                patterns = summary["patterns"]
                assert isinstance(patterns, dict)
                pattern_name = match.group(1).strip()
                patterns[pattern_name] = int(match.group(2))
        if in_category_stats:
            match = FAILURE_CATEGORY_RE.match(line)
            if match:
                categories = summary["categories"]
                assert isinstance(categories, dict)
                categories[match.group(1).strip()] = int(match.group(2))
    return summary


def format_delta(report: Report, previous_completed: Report | None) -> str:
    if report_status(report) not in {"完成", "复测完成"} or previous_completed is None:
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


def resolve_report_paths(explicit_paths: list[Path], patterns: list[str]) -> list[Path]:
    return resolve_markdown_paths(explicit_paths, patterns, is_locomo_eval_report_path, report_sort_key)


def resolve_failure_report_paths(explicit_paths: list[Path], patterns: list[str]) -> list[Path]:
    return resolve_markdown_paths(explicit_paths, patterns, is_locomo_failure_report_path, failure_report_sort_key)


def resolve_markdown_paths(explicit_paths: list[Path], patterns: list[str], predicate, sort_key) -> list[Path]:
    paths: list[Path] = []
    seen: set[Path] = set()
    for path in explicit_paths:
        add_markdown_path(paths, seen, path, predicate, filter_by_content=False)
    for pattern in patterns:
        for match in sorted(glob.glob(pattern), key=sort_key):
            add_markdown_path(paths, seen, Path(match), predicate, filter_by_content=True)
    return paths


def add_markdown_path(paths: list[Path], seen: set[Path], path: Path, predicate, filter_by_content: bool) -> None:
    if filter_by_content and not predicate(path):
        return
    if path.suffix.lower() != ".md":
        return
    normalized = Path(path)
    if normalized in seen:
        return
    seen.add(normalized)
    paths.append(normalized)


def is_locomo_eval_report_path(path: Path) -> bool:
    return markdown_first_line(path) == "# LoCoMo 长期记忆评测报告"


def is_locomo_failure_report_path(path: Path) -> bool:
    return markdown_first_line(path) == "# LoCoMo 失败清单"


def markdown_first_line(path: Path) -> str:
    if path.suffix.lower() != ".md":
        return ""
    try:
        with path.open("r", encoding="utf-8") as handle:
            return handle.readline().strip()
    except OSError:
        return ""


def report_sort_key(path_text: str) -> tuple[int, int, str]:
    path = Path(path_text)
    if match := ROUND_REPORT_RE.match(path.name):
        return (0, int(match.group(1)), path_text)
    return (1, 0, path_text)


def failure_report_sort_key(path_text: str) -> tuple[int, str]:
    return (0, path_text)


def main() -> int:
    parser = argparse.ArgumentParser(description="汇总多份 LoCoMo Markdown 评测报告。")
    parser.add_argument("reports", type=Path, nargs="*", help="LoCoMo Markdown 评测报告路径")
    parser.add_argument("--report-glob", action="append", default=[], help="可选，按 glob 批量追加 LoCoMo 评测报告路径")
    parser.add_argument("--completed-min-total", type=int, default=0, help="可选，过滤题数小于该值的完成报告；预检失败等非完成报告会保留")
    parser.add_argument("--failure-report", type=Path, action="append", default=[], help="可选，追加 LoCoMo 失败清单摘要")
    parser.add_argument("--failure-glob", action="append", default=[], help="可选，按 glob 批量追加 LoCoMo 失败清单摘要")
    parser.add_argument("-o", "--output", type=Path, help="输出 Markdown 文件路径；不填则输出到 stdout")
    args = parser.parse_args()

    report_paths = resolve_report_paths(args.reports, args.report_glob)
    if not report_paths:
        parser.error("至少提供一个 LoCoMo 评测报告路径或 --report-glob。")
    failure_paths = resolve_failure_report_paths(args.failure_report, args.failure_glob)
    reports = filter_reports_by_completed_min_total([parse_report(path) for path in report_paths], args.completed_min_total)
    output = render_index(reports, failure_paths)
    if args.output:
        args.output.parent.mkdir(parents=True, exist_ok=True)
        args.output.write_text(output, encoding="utf-8")
    else:
        print(output, end="")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
