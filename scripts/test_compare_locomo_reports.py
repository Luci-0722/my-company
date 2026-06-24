#!/usr/bin/env python3
"""测试 LoCoMo 报告解析和失败清单渲染。"""

from __future__ import annotations

import tempfile
import unittest
from pathlib import Path

from compare_locomo_reports import parse_report, render_failure_backlog


class CompareLoCoMoReportsTest(unittest.TestCase):
    def test_parse_report_extracts_recall_summary_from_markdown_block(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            report = Path(tmp) / "locomo-round-30.md"
            report.write_text(report_markdown(), encoding="utf-8")

            parsed = parse_report(report)
            item = parsed.items[("conv-44", "What kind of pastries did Andrew have?")]

            self.assertEqual(item.recall_summary, "Andrew 只想起了 pastries，但没有说出 croissants、muffins、tarts。")
            self.assertIn("Andrew and his girlfriend had croissants, muffins, and tarts.", item.evidence_text)

    def test_failure_backlog_includes_candidate_recall_summary(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            report = Path(tmp) / "locomo-round-30.md"
            report.write_text(report_markdown(), encoding="utf-8")

            backlog = render_failure_backlog(parse_report(report))

            self.assertIn("候选回忆：Andrew 只想起了 pastries，但没有说出 croissants、muffins、tarts。", backlog)
            self.assertIn("证据原文：- D3:17：Andrew and his girlfriend had croissants, muffins, and tarts.", backlog)
            self.assertIn("建议动作：读取命中 raw 的 adjacent_message_ids，并补全证据原文中的具体项。", backlog)

    def test_failure_backlog_groups_failure_patterns(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            report = Path(tmp) / "locomo-round-30.md"
            report.write_text(report_markdown(), encoding="utf-8")

            backlog = render_failure_backlog(parse_report(report))

            self.assertIn("## 失败模式", backlog)
            self.assertIn("- 答案遗漏：1", backlog)
            self.assertIn("错误模式：答案遗漏", backlog)
            self.assertIn("建议动作：扩展召回线索并强制补全清单项。", backlog)

    def test_failure_backlog_recommends_convergence_for_ambiguous_answers(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            report = Path(tmp) / "locomo-round-30.md"
            report.write_text(ambiguous_report_markdown(), encoding="utf-8")

            backlog = render_failure_backlog(parse_report(report))

            self.assertIn("错误模式：答案不收敛", backlog)
            self.assertIn("建议动作：按证据原文选择唯一答案，去掉未被问到的备选解释。", backlog)

    def test_failure_backlog_rerun_commands_use_full_message_window(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            report = Path(tmp) / "locomo-round-30.md"
            report.write_text(report_markdown(), encoding="utf-8")

            backlog = render_failure_backlog(parse_report(report))

            self.assertIn("NOCODE_MEMORY_LOCOMO_MESSAGE_LIMIT=0", backlog)


def report_markdown() -> str:
    return "\n".join([
        "# LoCoMo 长期记忆评测报告",
        "",
        "## 总览",
        "",
        "- 总体准确率：0/1 0.00%",
        "- open-domain：0/1 0.00%",
        "",
        "## QA 明细",
        "",
        "### 01 What kind of pastries did Andrew have?",
        "",
        "- 样本：conv-44",
        "- 类型：open-domain",
        "- 标准答案：croissants, muffins, and tarts",
        "- 证据：D3:17",
        "- 证据原文：",
        "  - D3:17：Andrew and his girlfriend had croissants, muffins, and tarts.",
        "- judge：0",
        "- 理由：候选回答遗漏了具体糕点。",
        "",
        "```markdown",
        "## 回忆结果",
        "",
        "Andrew 只想起了 pastries，但没有说出 croissants、muffins、tarts。",
        "",
        "## 证据",
        "",
        "- [[raw:D3:13]]",
        "```",
        "",
    ])


def ambiguous_report_markdown() -> str:
    return "\n".join([
        "# LoCoMo 长期记忆评测报告",
        "",
        "## 总览",
        "",
        "- 总体准确率：0/1 0.00%",
        "- temporal：0/1 0.00%",
        "",
        "## QA 明细",
        "",
        "### 01 When do Jolene and her partner plan to complete the game?",
        "",
        "- 样本：conv-48",
        "- 类型：temporal",
        "- 标准答案：Saturday after 27 January, 2023",
        "- 证据：D2:30",
        "- 证据原文：",
        "  - D2:30：Jolene planned to complete Walking Dead next Saturday.",
        "- judge：0",
        "- 理由：候选回答给出了 2023-01-28 和 2023-02-04 两个可能日期，答案不确定。",
        "",
        "```markdown",
        "## 回忆结果",
        "",
        "可能是 2023-01-28，也可能是 2023-02-04，取决于 next Saturday 的解释。",
        "",
        "## 证据",
        "",
        "- [[raw:D2:30]]",
        "```",
        "",
    ])


if __name__ == "__main__":
    unittest.main()
