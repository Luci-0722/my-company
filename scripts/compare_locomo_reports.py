#!/usr/bin/env python3
"""对比 LoCoMo Markdown 评测报告，或提取单份报告的失败清单。"""

from __future__ import annotations

import argparse
import re
import shlex
from collections.abc import Iterable
from dataclasses import dataclass
from pathlib import Path


HEADING_RE = re.compile(r"^###\s+(\d+)\s*(.*)$")
FIELD_RE = re.compile(r"^-\s*([^：]+)：(.*)$")
ACCURACY_RE = re.compile(r"^-\s*总体准确率：\s*(\d+)/(\d+)\s+([0-9.]+)%")
CATEGORY_RE = re.compile(r"^-\s*([^：]+)：\s*(\d+)/(\d+)\s+([0-9.]+)%$")
FAILURE_RERUN_MESSAGE_LIMIT = "0"


@dataclass(frozen=True)
class ReportItem:
    index: int
    sample: str
    question: str
    category: str
    answer: str
    evidence: str
    judge: int
    reason: str
    error: str
    evidence_text: str = ""
    recall_summary: str = ""

    @property
    def key(self) -> tuple[str, str]:
        return (self.sample, self.question)

    @property
    def passed(self) -> bool:
        return self.judge == 1 and not self.error.strip()


@dataclass(frozen=True)
class Report:
    path: Path
    passed: int
    total: int
    percent: float
    overview: dict[str, str]
    categories: dict[str, tuple[int, int, float]]
    items: dict[tuple[str, str], ReportItem]


def parse_report(path: Path) -> Report:
    lines = path.read_text(encoding="utf-8").splitlines()
    passed, total, percent = 0, 0, 0.0
    categories: dict[str, tuple[int, int, float]] = {}
    overview: dict[str, str] = {}
    items: dict[tuple[str, str], ReportItem] = {}
    current_index = 0
    current_question = ""
    fields: dict[str, str] = {}
    markdown_lines: list[str] = []
    in_markdown_block = False
    multiline_field = ""
    multiline_lines: list[str] = []

    def flush_multiline_field() -> None:
        nonlocal multiline_field, multiline_lines
        if multiline_field:
            fields[multiline_field] = compact_markdown_text(multiline_lines)
        multiline_field = ""
        multiline_lines = []

    def flush() -> None:
        nonlocal fields, current_index, current_question, markdown_lines
        flush_multiline_field()
        if not current_question and not fields and not markdown_lines:
            return
        sample = fields.get("样本", "").strip()
        if sample:
            judge_text = fields.get("judge", "0").strip()
            try:
                judge = int(judge_text)
            except ValueError:
                judge = 0
            item = ReportItem(
                index=current_index,
                sample=sample,
                question=current_question.strip(),
                category=fields.get("类型", "").strip(),
                answer=fields.get("标准答案", "").strip(),
                evidence=fields.get("证据", "").strip(),
                evidence_text=fields.get("证据原文", "").strip(),
                judge=judge,
                reason=fields.get("理由", "").strip(),
                error=fields.get("错误", "").strip(),
                recall_summary=extract_markdown_section(markdown_lines, "回忆结果"),
            )
            items[item.key] = item
        current_index = 0
        current_question = ""
        fields = {}
        markdown_lines = []

    for line in lines:
        if in_markdown_block:
            if line.strip() == "```":
                in_markdown_block = False
            else:
                markdown_lines.append(line)
            continue
        if current_question and line.strip() == "```markdown":
            flush_multiline_field()
            in_markdown_block = True
            markdown_lines = []
            continue
        if multiline_field and line.startswith("  "):
            multiline_lines.append(line.strip())
            continue
        if multiline_field:
            flush_multiline_field()
        if match := ACCURACY_RE.match(line):
            passed, total, percent = int(match.group(1)), int(match.group(2)), float(match.group(3))
            continue
        if match := CATEGORY_RE.match(line):
            name = match.group(1).strip()
            if name not in {
                "总体准确率",
                "开始时间",
                "结束时间",
                "run_id",
                "git_commit",
                "dataset_source",
                "dataset_sha256",
                "模型",
                "sample_offset",
                "sample_limit",
                "qa_offset",
                "qa_limit",
                "message_limit",
                "min_accuracy_percent",
                "min_category_accuracy_percent",
                "运行错误",
                "平均 organize",
                "平均 recall",
                "平均 judge",
                "平均总耗时",
                "备注",
            }:
                categories[name] = (int(match.group(2)), int(match.group(3)), float(match.group(4)))
            continue
        if match := HEADING_RE.match(line):
            flush()
            current_index = int(match.group(1))
            current_question = match.group(2).strip()
            continue
        if match := FIELD_RE.match(line):
            key = match.group(1).strip()
            value = match.group(2).strip()
            if not current_question:
                overview[key] = value
            if current_question and key == "证据原文" and value == "":
                multiline_field = key
                multiline_lines = []
            else:
                fields[key] = value
    flush()
    return Report(path=path, passed=passed, total=total, percent=percent, overview=overview, categories=categories, items=items)


def item_label(item: ReportItem) -> str:
    question = item.question or "无题目"
    category = item.category or "unknown"
    return f"{item.sample} / {category} / {question}"


def extract_markdown_section(lines: list[str], title: str) -> str:
    section_lines: list[str] = []
    in_section = False
    heading = "## " + title
    for line in lines:
        stripped = line.strip()
        if stripped == heading:
            in_section = True
            continue
        if in_section and stripped.startswith("## "):
            break
        if in_section:
            section_lines.append(line)
    return compact_markdown_text(section_lines)


def compact_markdown_text(lines: list[str]) -> str:
    text = " ".join(line.strip() for line in lines if line.strip())
    return re.sub(r"\s+", " ", text).strip()


def render_item(item: ReportItem) -> str:
    parts = [f"- {item_label(item)}"]
    if item.index:
        parts.append(f"  - 切片题号：{item.index:02d}")
    if item.answer:
        parts.append(f"  - 标准答案：{item.answer}")
    if item.evidence_text:
        parts.append(f"  - 证据原文：{item.evidence_text}")
    if item.recall_summary:
        parts.append(f"  - 候选回忆：{item.recall_summary}")
    if not item.passed:
        parts.append(f"  - 错误模式：{failure_pattern(item)}")
        parts.append(f"  - 建议动作：{failure_item_action(item)}")
    if item.error:
        parts.append(f"  - 错误：{item.error}")
    elif item.reason:
        parts.append(f"  - 理由：{item.reason}")
    return "\n".join(parts)


def failure_pattern(item: ReportItem) -> str:
    text = " ".join([item.reason, item.recall_summary, item.error]).lower()
    if contains_any(text, ["遗漏", "缺少", "未提及", "没有说出", "missing", "omitted"]):
        return "答案遗漏"
    if contains_any(text, ["歧义", "无法确定", "不确定", "ambiguous", "uncertain"]):
        return "答案不收敛"
    if contains_any(text, ["矛盾", "相反", "contradict"]):
        return "证据矛盾"
    if contains_any(text, ["错误地", "描述的是", "被", "干扰", "wrong event", "distractor"]):
        return "干扰事件"
    if item.error.strip():
        return "运行错误"
    return "其他"


def failure_item_action(item: ReportItem) -> str:
    pattern = failure_pattern(item)
    text = " ".join([item.question, item.reason, item.recall_summary, item.evidence_text]).lower()
    if pattern == "答案遗漏":
        if contains_any(text, ["kind", "types", "ways", "清单", "具体", "croissants", "muffins", "tarts", "fixing cars"]):
            return "读取命中 raw 的 adjacent_message_ids，并补全证据原文中的具体项。"
        return "扩大 raw 搜索词并逐条核对标准答案中的缺失项。"
    if pattern == "答案不收敛":
        return "按证据原文选择唯一答案，去掉未被问到的备选解释。"
    if pattern == "证据矛盾":
        return "以证据原文为准重读 raw，禁止用概括记忆否定已出现的具体事实。"
    if pattern == "干扰事件":
        return "收紧实体、时间范围和动作词，只保留同时匹配问题维度的证据。"
    if pattern == "运行错误":
        return "先修复模型调用、超时或工具错误，再重新计入准确率。"
    return "补充失败样本的证据原文和候选回忆后再细分处理。"


def failure_pattern_action(pattern: str) -> str:
    actions = {
        "答案遗漏": "扩展召回线索并强制补全清单项。",
        "答案不收敛": "强化答案收敛规则，避免输出多候选或不确定表达。",
        "证据矛盾": "优先精读正向 raw evidence，避免被概括记忆覆盖。",
        "干扰事件": "提高实体、时间范围和事件动作的匹配约束。",
        "运行错误": "先修复评测运行或模型调用错误。",
        "其他": "人工检查失败条目并补充更细的模式规则。",
    }
    return actions.get(pattern, actions["其他"])


def contains_any(text: str, needles: Iterable[str]) -> bool:
    return any(needle in text for needle in needles)


def render_comparison(base: Report, current: Report) -> str:
    base_keys = set(base.items)
    current_keys = set(current.items)
    shared_keys = sorted(base_keys & current_keys)
    fixed = [current.items[key] for key in shared_keys if not base.items[key].passed and current.items[key].passed]
    regressed = [current.items[key] for key in shared_keys if base.items[key].passed and not current.items[key].passed]
    still_failing = [current.items[key] for key in sorted(current_keys) if not current.items[key].passed]
    new_items = [current.items[key] for key in sorted(current_keys - base_keys)]
    removed_items = [base.items[key] for key in sorted(base_keys - current_keys)]

    lines = [
        "# LoCoMo 报告对比",
        "",
        "## 总览",
        "",
        f"- 基线：{base.path}，{base.passed}/{base.total} {base.percent:.2f}%",
        f"- 当前：{current.path}，{current.passed}/{current.total} {current.percent:.2f}%",
        f"- 变化：{current.passed - base.passed:+d} 题，{current.percent - base.percent:+.2f} 个百分点",
        f"- 修复：{len(fixed)}",
        f"- 回归：{len(regressed)}",
        f"- 当前失败：{len(still_failing)}",
    ]
    if new_items or removed_items:
        lines.extend([
            f"- 新增题目：{len(new_items)}",
            f"- 移除题目：{len(removed_items)}",
        ])

    lines.extend(["", "## 运行元数据", ""])
    for key in (
        "run_id",
        "git_commit",
        "dataset_source",
        "dataset_sha256",
        "模型",
        "sample_ids",
        "question_regex",
        "sample_offset",
        "sample_limit",
        "qa_offset",
        "qa_limit",
        "message_limit",
        "min_accuracy_percent",
        "min_category_accuracy_percent",
        "运行错误",
        "平均 organize",
        "平均 recall",
        "平均 judge",
        "平均总耗时",
    ):
        base_value = base.overview.get(key, "-")
        current_value = current.overview.get(key, "-")
        if base_value == "-" and current_value == "-":
            continue
        lines.append(f"- {key}：{base_value} -> {current_value}")

    if still_failing:
        lines.extend([
            "",
            "## 当前失败复测命令",
            "",
            "```bash",
            render_failure_rerun_command_for_items(
                still_failing,
                current.overview.get("message_limit", "120"),
                current.overview.get("min_accuracy_percent", "100"),
                current.overview.get("min_category_accuracy_percent", "100"),
                "docs/memory-evaluation/locomo-rerun-current-failures.md",
            ),
            "```",
        ])

    lines.extend(["", "## 分类变化", ""])
    category_names = sorted(set(base.categories) | set(current.categories))
    if not category_names:
        lines.append("- 无分类统计")
    for name in category_names:
        base_category = base.categories.get(name, (0, 0, 0.0))
        current_category = current.categories.get(name, (0, 0, 0.0))
        lines.append(
            f"- {name}：{base_category[0]}/{base_category[1]} {base_category[2]:.2f}% -> "
            f"{current_category[0]}/{current_category[1]} {current_category[2]:.2f}% "
            f"({current_category[2] - base_category[2]:+.2f}pp)"
        )

    sections = [
        ("已修复", fixed),
        ("回归", regressed),
        ("当前仍失败", still_failing),
    ]
    if new_items:
        sections.append(("当前新增题目", new_items))
    if removed_items:
        sections.append(("当前缺失题目", removed_items))

    for title, entries in sections:
        lines.extend(["", f"## {title}", ""])
        if not entries:
            lines.append("- 无")
            continue
        for item in entries:
            lines.append(render_item(item))

    return "\n".join(lines).rstrip() + "\n"


def render_failure_backlog(report: Report, rerun_report: str = "docs/memory-evaluation/locomo-rerun-failures.md") -> str:
    failing = [item for item in sorted(report.items.values(), key=lambda item: (item.category, item.sample, item.question)) if not item.passed]
    by_category: dict[str, list[ReportItem]] = {}
    for item in failing:
        by_category.setdefault(item.category or "unknown", []).append(item)
    sample_ids, question_regex = rerun_filters_for_items(failing)

    lines = [
        "# LoCoMo 失败清单",
        "",
        "## 总览",
        "",
        f"- 报告：{report.path}",
        f"- 总体准确率：{report.passed}/{report.total} {report.percent:.2f}%",
        f"- 失败题数：{len(failing)}",
    ]
    for key in (
        "run_id",
        "git_commit",
        "dataset_source",
        "dataset_sha256",
        "sample_offset",
        "sample_limit",
        "qa_offset",
        "qa_limit",
        "message_limit",
        "min_accuracy_percent",
        "min_category_accuracy_percent",
        "运行错误",
        "平均 organize",
        "平均 recall",
        "平均 judge",
        "平均总耗时",
    ):
        if value := report.overview.get(key):
            lines.append(f"- {key}：{value}")
    if failing:
        lines.extend(["", "## 失败模式", ""])
        for pattern, count in sorted(count_failure_patterns(failing).items(), key=lambda item: (-item[1], item[0])):
            lines.append(f"- {pattern}：{count}")
            lines.append(f"  - 建议动作：{failure_pattern_action(pattern)}")
        lines.extend([
            "",
            "## 建议复测过滤",
            "",
            f"- NOCODE_MEMORY_LOCOMO_SAMPLE_IDS：{','.join(sample_ids)}",
            f"- NOCODE_MEMORY_LOCOMO_QUESTION_REGEX：{question_regex}",
            "",
            "## 建议复测命令",
            "",
            "```bash",
            render_failure_rerun_command(
                sample_ids,
                question_regex,
                FAILURE_RERUN_MESSAGE_LIMIT,
                report.overview.get("min_accuracy_percent", "100"),
                report.overview.get("min_category_accuracy_percent", "100"),
                rerun_report,
            ),
            "```",
        ])
    lines.extend(["", "## 分类统计", ""])
    if not by_category:
        lines.append("- 无失败项")
    for category in sorted(by_category):
        lines.append(f"- {category}：{len(by_category[category])}")

    if by_category:
        lines.extend(["", "## 分类复测命令", ""])
        for category in sorted(by_category):
            category_report = rerun_report_for_category(rerun_report, category)
            lines.extend([
                f"### {category}",
                "",
                "```bash",
                render_failure_rerun_command_for_items(
                    by_category[category],
                    FAILURE_RERUN_MESSAGE_LIMIT,
                    report.overview.get("min_accuracy_percent", "100"),
                    report.overview.get("min_category_accuracy_percent", "100"),
                    category_report,
                ),
                "```",
                "",
            ])

    for category in sorted(by_category):
        lines.extend(["", f"## {category}", ""])
        for item in by_category[category]:
            lines.append(render_item(item))
            if item.evidence:
                lines.append(f"  - 证据：{item.evidence}")
    return "\n".join(lines).rstrip() + "\n"


def count_failure_patterns(items: list[ReportItem]) -> dict[str, int]:
    counts: dict[str, int] = {}
    for item in items:
        pattern = failure_pattern(item)
        counts[pattern] = counts.get(pattern, 0) + 1
    return counts


def render_failure_rerun_command_for_items(items: list[ReportItem], message_limit: str, min_accuracy: str, min_category_accuracy: str, rerun_report: str) -> str:
    sample_ids, question_regex = rerun_filters_for_items(items)
    return render_failure_rerun_command(sample_ids, question_regex, message_limit, min_accuracy, min_category_accuracy, rerun_report)


def rerun_report_for_category(rerun_report: str, category: str) -> str:
    path = Path(rerun_report or "docs/memory-evaluation/locomo-rerun-failures.md")
    suffix = path.suffix or ".md"
    stem = path.stem
    safe_category = re.sub(r"[^A-Za-z0-9_.-]+", "-", category.strip() or "unknown").strip("-") or "unknown"
    return str(path.with_name(f"{stem}-{safe_category}{suffix}"))


def rerun_filters_for_items(items: list[ReportItem]) -> tuple[list[str], str]:
    sample_ids = unique_non_empty(item.sample for item in items)
    question_regex = "|".join(re.escape(item.question) for item in items if item.question)
    return sample_ids, question_regex


def render_failure_rerun_command(sample_ids: list[str], question_regex: str, message_limit: str, min_accuracy: str, min_category_accuracy: str, rerun_report: str) -> str:
    env = [
        ("NOCODE_MEMORY_LOCOMO_EVAL", "1"),
        ("NOCODE_MEMORY_LOCOMO_BASE_URL", "https://api.deepseek.com/v1"),
        ("NOCODE_MEMORY_LOCOMO_API_KEY", "$DEEPSEEK_API_KEY"),
        ("NOCODE_MEMORY_LOCOMO_MODEL", "deepseek-v4-flash"),
        ("NOCODE_MEMORY_LOCOMO_SAMPLE_IDS", ",".join(sample_ids)),
        ("NOCODE_MEMORY_LOCOMO_QUESTION_REGEX", question_regex),
        ("NOCODE_MEMORY_LOCOMO_SAMPLE_OFFSET", "0"),
        ("NOCODE_MEMORY_LOCOMO_SAMPLE_LIMIT", "0"),
        ("NOCODE_MEMORY_LOCOMO_QA_OFFSET", "0"),
        ("NOCODE_MEMORY_LOCOMO_QA_LIMIT", "0"),
        ("NOCODE_MEMORY_LOCOMO_MESSAGE_LIMIT", message_limit or "120"),
        ("NOCODE_MEMORY_LOCOMO_REPORT", rerun_report or "docs/memory-evaluation/locomo-rerun-failures.md"),
        ("NOCODE_MEMORY_LOCOMO_MIN_ACCURACY_PERCENT", min_accuracy or "100"),
        ("NOCODE_MEMORY_LOCOMO_MIN_CATEGORY_ACCURACY_PERCENT", min_category_accuracy or "100"),
    ]
    parts = []
    for key, value in env:
        if key == "NOCODE_MEMORY_LOCOMO_API_KEY":
            parts.append(f"{key}={value}")
        else:
            parts.append(f"{key}={shlex.quote(value)}")
    parts.append("go test ./internal/memoryruntime -run TestMemoryLoCoMoEvaluationWithConfiguredModel -count=1 -v -timeout=90m")
    return " \\\n".join(parts)


def render_full_eval_command(report: Report, output_report: str) -> str:
    env = [
        ("NOCODE_MEMORY_LOCOMO_EVAL", "1"),
        ("NOCODE_MEMORY_LOCOMO_BASE_URL", "https://api.deepseek.com/v1"),
        ("NOCODE_MEMORY_LOCOMO_API_KEY", "$DEEPSEEK_API_KEY"),
        ("NOCODE_MEMORY_LOCOMO_MODEL", report.overview.get("模型", "deepseek-v4-flash") or "deepseek-v4-flash"),
        ("NOCODE_MEMORY_LOCOMO_SAMPLE_OFFSET", report.overview.get("sample_offset", "0") or "0"),
        ("NOCODE_MEMORY_LOCOMO_SAMPLE_LIMIT", report.overview.get("sample_limit", "10") or "10"),
        ("NOCODE_MEMORY_LOCOMO_QA_OFFSET", report.overview.get("qa_offset", "10") or "10"),
        ("NOCODE_MEMORY_LOCOMO_QA_LIMIT", report.overview.get("qa_limit", "10") or "10"),
        ("NOCODE_MEMORY_LOCOMO_MESSAGE_LIMIT", report.overview.get("message_limit", "120") or "120"),
        ("NOCODE_MEMORY_LOCOMO_REPORT", output_report),
        ("NOCODE_MEMORY_LOCOMO_MIN_ACCURACY_PERCENT", report.overview.get("min_accuracy_percent", "100") or "100"),
        ("NOCODE_MEMORY_LOCOMO_MIN_CATEGORY_ACCURACY_PERCENT", report.overview.get("min_category_accuracy_percent", "100") or "100"),
    ]
    parts = []
    for key, value in env:
        if key == "NOCODE_MEMORY_LOCOMO_API_KEY":
            parts.append(f"{key}={value}")
        else:
            parts.append(f"{key}={shlex.quote(value)}")
    parts.append("go test ./internal/memoryruntime -run TestMemoryLoCoMoEvaluationWithConfiguredModel -count=1 -v -timeout=90m")
    return " \\\n".join(parts)


def unique_non_empty(values: Iterable[object]) -> list[str]:
    seen: set[str] = set()
    out: list[str] = []
    for value in values:
        value = str(value).strip()
        if not value or value in seen:
            continue
        seen.add(value)
        out.append(value)
    return out


def main() -> int:
    parser = argparse.ArgumentParser(description="对比 LoCoMo Markdown 评测报告，或提取单份报告失败清单。")
    parser.add_argument("base", type=Path, help="基线报告路径；使用 --failures 时表示要提取的报告路径")
    parser.add_argument("current", type=Path, nargs="?", help="当前报告路径；使用 --failures 时不需要")
    parser.add_argument("-o", "--output", type=Path, help="输出 Markdown 文件路径；不填则输出到 stdout")
    parser.add_argument("--failures", action="store_true", help="只提取单份报告中的失败项")
    parser.add_argument("--rerun-report", default="docs/memory-evaluation/locomo-rerun-failures.md", help="失败清单建议复测命令中的报告输出路径")
    args = parser.parse_args()

    if args.failures:
        output = render_failure_backlog(parse_report(args.base), args.rerun_report)
    else:
        if args.current is None:
            parser.error("对比模式需要提供 current 报告路径；提取失败清单请使用 --failures")
        output = render_comparison(parse_report(args.base), parse_report(args.current))
    if args.output:
        args.output.parent.mkdir(parents=True, exist_ok=True)
        args.output.write_text(output, encoding="utf-8")
    else:
        print(output, end="")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
