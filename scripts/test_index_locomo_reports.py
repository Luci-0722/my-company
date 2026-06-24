#!/usr/bin/env python3
"""测试 LoCoMo 评测索引脚本。"""

from __future__ import annotations

import unittest
import tempfile
from pathlib import Path

from compare_locomo_reports import Report, ReportItem
from index_locomo_reports import filter_reports_by_completed_min_total, render_index


class IndexLoCoMoReportsTest(unittest.TestCase):
    def test_filter_reports_by_completed_min_total_keeps_preflight_failures(self) -> None:
        smoke = make_report("locomo-smoke.md", total=1)
        full = make_report("locomo-round-30.md", total=100)
        preflight = make_report(
            "locomo-rerun-failures-temporal.md",
            total=0,
            notes="模型预检失败：Insufficient Balance",
        )

        filtered = filter_reports_by_completed_min_total([smoke, full, preflight], 100)

        self.assertEqual([report.path.name for report in filtered], ["locomo-round-30.md", "locomo-rerun-failures-temporal.md"])

    def test_filter_reports_keeps_small_rerun_reports(self) -> None:
        smoke = make_report("locomo-smoke.md", total=1)
        full = make_report("locomo-round-30.md", total=100, percent=96.0)
        rerun = make_report("locomo-rerun-failures-temporal.md", total=2)

        filtered = filter_reports_by_completed_min_total([smoke, full, rerun], 100)

        self.assertEqual([report.path.name for report in filtered], ["locomo-round-30.md", "locomo-rerun-failures-temporal.md"])

    def test_small_rerun_reports_do_not_replace_primary_focus(self) -> None:
        full = make_report("locomo-round-30.md", total=100, percent=96.0)
        rerun = make_report("locomo-rerun-failures-temporal.md", total=2)

        index = render_index([full, rerun])

        self.assertIn("docs/memory-evaluation/locomo-rerun-failures-temporal.md", index)
        self.assertIn("- 最新完成报告：docs/memory-evaluation/locomo-round-30.md", index)

    def test_preflight_failure_is_called_out_as_runtime_issue(self) -> None:
        full = make_report("locomo-round-30.md", total=100, percent=96.0)
        preflight = make_report(
            "locomo-rerun-failures-temporal.md",
            total=0,
            notes="模型预检失败：LoCoMo 模型预检失败：openai request failed: status=402 body=Insufficient Balance",
        )

        index = render_index([full, preflight])

        self.assertIn("## 当前运行问题", index)
        self.assertIn("- 最近预检失败：docs/memory-evaluation/locomo-rerun-failures-temporal.md", index)
        self.assertIn("- 性质：API 或模型配置问题，不计入 LoCoMo 准确率。", index)
        self.assertIn("status=402 body=Insufficient Balance", index)

    def test_passed_category_rerun_is_removed_from_next_failure_focus(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            failure_report = Path(tmp) / "locomo-round-30-failures.md"
            failure_report.write_text(failure_report_markdown(), encoding="utf-8")
            full = make_report("locomo-round-30.md", total=100, percent=96.0)
            rerun = make_report("locomo-rerun-failures-temporal.md", total=2)

            index = render_index([full, rerun], [failure_report])

            self.assertIn("- 已通过复测分类：temporal", index)
            self.assertIn("- 优先复测分类：open-domain（1 题）", index)
            self.assertIn("- 失败模式：答案遗漏 2，答案不收敛 1", index)
            self.assertIn("- 首要建议动作：扩展召回线索并强制补全清单项。", index)
            self.assertIn("NOCODE_MEMORY_LOCOMO_REPORT=docs/memory-evaluation/locomo-rerun-failures-open-domain.md", index)
            self.assertNotIn("- 优先复测分类：temporal", index)

    def test_partial_category_rerun_only_recommends_remaining_items(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            failure_report = Path(tmp) / "locomo-round-30-failures.md"
            failure_report.write_text(failure_report_markdown(include_items=True), encoding="utf-8")
            full = make_report("locomo-round-30.md", total=100, percent=96.0)
            rerun = make_report(
                "locomo-rerun-failures-temporal.md",
                total=2,
                passed=1,
                percent=50.0,
                items=[
                    make_item("conv-48", "temporal", "When do Jolene and her partner plan to complete the game \"Walking Dead\"?", passed=True),
                    make_item("conv-49", "temporal", "What significant event happened in Sam's life towards the end of summer 2023?", passed=False),
                ],
            )

            index = render_index([full, rerun], [failure_report])

            self.assertIn("- 优先复测分类：temporal（1 题）", index)
            self.assertIn("- 首要条目建议：扩大 raw 搜索词并逐条核对标准答案中的缺失项。", index)
            self.assertIn("NOCODE_MEMORY_LOCOMO_SAMPLE_IDS=conv-49", index)
            self.assertIn("What\\ significant\\ event\\ happened", index)
            self.assertNotIn("NOCODE_MEMORY_LOCOMO_SAMPLE_IDS=conv-48,conv-49", index)
            self.assertNotIn("When\\ do\\ Jolene", index)


def make_report(name: str, total: int, notes: str = "", percent: float | None = None, passed: int | None = None, items: list[ReportItem] | None = None) -> Report:
    passed_count = passed if passed is not None else total
    return Report(
        path=Path("docs/memory-evaluation") / name,
        passed=passed_count,
        total=total,
        percent=percent if percent is not None else (100.0 if total else 0.0),
        overview={"备注": notes} if notes else {},
        categories={},
        items={item.key: item for item in items or []},
    )


def make_item(sample: str, category: str, question: str, passed: bool) -> ReportItem:
    return ReportItem(
        index=0,
        sample=sample,
        question=question,
        category=category,
        answer="",
        evidence="",
        judge=1 if passed else 0,
        reason="",
        error="",
    )


def failure_report_markdown(include_items: bool = False) -> str:
    lines = [
        "# LoCoMo 失败清单",
        "",
        "## 总览",
        "",
        "- 报告：docs/memory-evaluation/locomo-round-30.md",
        "- 失败题数：3",
        "",
        "## 失败模式",
        "",
        "- 答案遗漏：2",
        "  - 建议动作：扩展召回线索并强制补全清单项。",
        "- 答案不收敛：1",
        "  - 建议动作：强化答案收敛规则，避免输出多候选或不确定表达。",
        "",
        "## 分类统计",
        "",
        "- open-domain：1",
        "- temporal：2",
        "",
        "## 分类复测命令",
        "",
        "### open-domain",
        "",
        "```bash",
        "NOCODE_MEMORY_LOCOMO_REPORT=docs/memory-evaluation/locomo-rerun-failures-open-domain.md go test ./internal/memoryruntime",
        "```",
        "",
        "### temporal",
        "",
        "```bash",
        "NOCODE_MEMORY_LOCOMO_REPORT=docs/memory-evaluation/locomo-rerun-failures-temporal.md go test ./internal/memoryruntime",
        "```",
    ]
    if include_items:
        lines.extend([
            "",
            "## temporal",
            "",
            "- conv-48 / temporal / When do Jolene and her partner plan to complete the game \"Walking Dead\"?",
            "  - 标准答案：Saturday after 27 January, 2023",
            "  - 建议动作：按证据原文选择唯一答案，去掉未被问到的备选解释。",
            "- conv-49 / temporal / What significant event happened in Sam's life towards the end of summer 2023?",
            "  - 标准答案：He fell in love with a Canadian woman",
            "  - 建议动作：扩大 raw 搜索词并逐条核对标准答案中的缺失项。",
        ])
    return "\n".join(lines)


if __name__ == "__main__":
    unittest.main()
