#!/usr/bin/env python3
"""测试 LoCoMo 迭代刷新脚本。"""

from __future__ import annotations

import tempfile
import unittest
from pathlib import Path

from refresh_locomo_iteration import refresh_locomo_iteration, resolve_report_globs


class RefreshLoCoMoIterationTest(unittest.TestCase):
    def test_refresh_uses_latest_main_report_and_keeps_preflight_failure(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            smoke = root / "locomo-smoke.md"
            round30 = root / "locomo-round-30.md"
            preflight = root / "locomo-rerun-failures-temporal.md"
            failure_report = root / "locomo-round-30-failures.md"
            index = root / "locomo-index.md"

            smoke.write_text(report_markdown(1, 1, []), encoding="utf-8")
            round30.write_text(report_markdown(99, 100, [("conv-x", "temporal", "When did it happen?", "Saturday")]), encoding="utf-8")
            preflight.write_text(preflight_markdown(), encoding="utf-8")

            next_command = refresh_locomo_iteration(
                report_paths=[smoke, round30, preflight],
                completed_min_total=100,
                failure_report=failure_report,
                rerun_report=root / "locomo-rerun-failures.md",
                index_path=index,
            )

            failure_content = failure_report.read_text(encoding="utf-8")
            index_content = index.read_text(encoding="utf-8")
            self.assertIn("失败题数：1", failure_content)
            self.assertIn("NOCODE_MEMORY_LOCOMO_SAMPLE_IDS=conv-x", next_command)
            self.assertIn(str(round30), index_content)
            self.assertIn(str(preflight), index_content)
            self.assertNotIn(str(smoke), index_content)
            self.assertIn("最新完成报告：" + str(round30), index_content)

    def test_report_glob_only_loads_eval_reports(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            eval_report = root / "locomo-round-30.md"
            failure_backlog = root / "locomo-round-30-failures.md"
            eval_report.write_text(report_markdown(99, 100, []), encoding="utf-8")
            failure_backlog.write_text("# LoCoMo 失败清单\n\n- 总体准确率：96/100 96.00%\n", encoding="utf-8")

            paths = resolve_report_globs([str(root / "locomo-*.md")])

            self.assertEqual(paths, [eval_report])

    def test_refresh_sorts_explicit_reports_before_selecting_latest(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            round29 = root / "locomo-round-29.md"
            round30 = root / "locomo-round-30.md"
            failure_report = root / "locomo-failures.md"
            index = root / "locomo-index.md"
            round29.write_text(report_markdown(98, 100, [("conv-old", "temporal", "Old failure?", "old")]), encoding="utf-8")
            round30.write_text(report_markdown(99, 100, [("conv-new", "temporal", "New failure?", "new")]), encoding="utf-8")

            next_command = refresh_locomo_iteration(
                report_paths=[round30, round29],
                completed_min_total=100,
                failure_report=failure_report,
                rerun_report=root / "locomo-rerun-failures.md",
                index_path=index,
            )

            self.assertIn("NOCODE_MEMORY_LOCOMO_SAMPLE_IDS=conv-new", next_command)
            self.assertIn("报告：" + str(round30), failure_report.read_text(encoding="utf-8"))

    def test_refresh_keeps_small_rerun_report_without_replacing_primary_focus(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            round30 = root / "locomo-round-30.md"
            rerun = root / "locomo-rerun-failures-temporal.md"
            failure_report = root / "locomo-round-30-failures.md"
            index = root / "locomo-index.md"
            round30.write_text(report_markdown(99, 100, [("conv-new", "temporal", "New failure?", "new")]), encoding="utf-8")
            rerun.write_text(report_markdown(2, 2, []), encoding="utf-8")

            refresh_locomo_iteration(
                report_paths=[round30, rerun],
                completed_min_total=100,
                failure_report=failure_report,
                rerun_report=root / "locomo-rerun-failures.md",
                index_path=index,
            )

            index_content = index.read_text(encoding="utf-8")
            self.assertIn(str(rerun), index_content)
            self.assertIn("| " + str(rerun) + " | 复测完成 |", index_content)
            self.assertIn("- 最新完成报告：" + str(round30), index_content)

    def test_refresh_recommends_next_category_after_rerun_passes(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            round30 = root / "locomo-round-30.md"
            temporal_rerun = root / "locomo-rerun-failures-temporal.md"
            failure_report = root / "locomo-round-30-failures.md"
            index = root / "locomo-index.md"
            round30.write_text(report_markdown(98, 100, [("conv-open", "open-domain", "Open failure?", "open"), ("conv-time", "temporal", "Temporal failure?", "time")]), encoding="utf-8")
            temporal_rerun.write_text(report_markdown(1, 1, []), encoding="utf-8")

            refresh_locomo_iteration(
                report_paths=[round30, temporal_rerun],
                completed_min_total=100,
                failure_report=failure_report,
                rerun_report=root / "locomo-rerun-failures.md",
                index_path=index,
            )

            index_content = index.read_text(encoding="utf-8")
            self.assertIn("- 已通过复测分类：temporal", index_content)
            self.assertIn("- 优先复测分类：open-domain（1 题）", index_content)

    def test_refresh_recommends_only_remaining_items_after_partial_rerun(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            round30 = root / "locomo-round-30.md"
            temporal_rerun = root / "locomo-rerun-failures-temporal.md"
            failure_report = root / "locomo-round-30-failures.md"
            index = root / "locomo-index.md"
            round30.write_text(report_markdown(98, 100, [("conv-48", "temporal", "First temporal failure?", "first"), ("conv-49", "temporal", "Second temporal failure?", "second")]), encoding="utf-8")
            temporal_rerun.write_text(rerun_report_markdown([
                ("conv-48", "temporal", "First temporal failure?", 0),
                ("conv-49", "temporal", "Second temporal failure?", 1),
            ]), encoding="utf-8")

            command = refresh_locomo_iteration(
                report_paths=[round30, temporal_rerun],
                completed_min_total=100,
                failure_report=failure_report,
                rerun_report=root / "locomo-rerun-failures.md",
                index_path=index,
            )

            self.assertIn("NOCODE_MEMORY_LOCOMO_SAMPLE_IDS=conv-48", command)
            self.assertIn("First\\ temporal\\ failure", command)
            self.assertNotIn("conv-48,conv-49", command)
            self.assertNotIn("Second\\ temporal\\ failure", command)

    def test_refresh_recommends_next_full_round_when_failures_are_resolved(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            round30 = root / "locomo-round-30.md"
            temporal_rerun = root / "locomo-rerun-failures-temporal.md"
            failure_report = root / "locomo-round-30-failures.md"
            index = root / "locomo-index.md"
            round30.write_text(report_markdown(99, 100, [("conv-time", "temporal", "Temporal failure?", "time")]), encoding="utf-8")
            temporal_rerun.write_text(report_markdown(1, 1, []), encoding="utf-8")

            command = refresh_locomo_iteration(
                report_paths=[round30, temporal_rerun],
                completed_min_total=100,
                failure_report=failure_report,
                rerun_report=root / "locomo-rerun-failures.md",
                index_path=index,
            )

            index_content = index.read_text(encoding="utf-8")
            self.assertIn("NOCODE_MEMORY_LOCOMO_REPORT=" + str(root / "locomo-round-31.md"), command)
            self.assertIn("NOCODE_MEMORY_LOCOMO_SAMPLE_LIMIT=10", command)
            self.assertIn("NOCODE_MEMORY_LOCOMO_QA_LIMIT=10", command)
            self.assertIn("### 下一步推荐主评测命令", index_content)
            self.assertIn(command, index_content)

    def test_refresh_accepts_standalone_completed_rerun_report(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            rerun = root / "locomo-rerun-three-failures-after-guard.md"
            failure_report = root / "locomo-rerun-three-failures-after-guard-failures.md"
            index = root / "locomo-index.md"
            rerun.write_text(report_markdown(3, 3, []), encoding="utf-8")

            command = refresh_locomo_iteration(
                report_paths=[rerun],
                completed_min_total=3,
                failure_report=failure_report,
                rerun_report=root / "locomo-rerun-failures.md",
                index_path=index,
            )

            index_content = index.read_text(encoding="utf-8")
            self.assertIn("| " + str(rerun) + " | 复测完成 | 3/3 100.00% |", index_content)
            self.assertIn("NOCODE_MEMORY_LOCOMO_REPORT=" + str(root / "locomo-round-next.md"), command)


def report_markdown(passed: int, total: int, failures: list[tuple[str, str, str, str]]) -> str:
    lines = [
        "# LoCoMo 长期记忆评测报告",
        "",
        "## 总览",
        "",
        f"- 总体准确率：{passed}/{total} {passed / total * 100:.2f}%",
        f"- temporal：{passed}/{total} {passed / total * 100:.2f}%",
        "",
        "## QA 明细",
        "",
    ]
    for index, (sample, category, question, answer) in enumerate(failures, start=1):
        lines.extend([
            f"### {index:02d} {question}",
            "",
            f"- 样本：{sample}",
            f"- 类型：{category}",
            f"- 标准答案：{answer}",
            "- 证据：D1:1",
            "- judge：0",
            "- 理由：候选回答错误。",
            "",
        ])
    return "\n".join(lines)


def rerun_report_markdown(items: list[tuple[str, str, str, int]]) -> str:
    passed = sum(1 for *_rest, judge in items if judge == 1)
    total = len(items)
    lines = [
        "# LoCoMo 长期记忆评测报告",
        "",
        "## 总览",
        "",
        f"- 总体准确率：{passed}/{total} {passed / total * 100:.2f}%",
        f"- temporal：{passed}/{total} {passed / total * 100:.2f}%",
        "",
        "## QA 明细",
        "",
    ]
    for index, (sample, category, question, judge) in enumerate(items, start=1):
        lines.extend([
            f"### {index:02d} {question}",
            "",
            f"- 样本：{sample}",
            f"- 类型：{category}",
            "- 标准答案：expected",
            "- 证据：D1:1",
            f"- judge：{judge}",
            "- 理由：测试结果。",
            "",
        ])
    return "\n".join(lines)


def preflight_markdown() -> str:
    return "\n".join([
        "# LoCoMo 长期记忆评测报告",
        "",
        "## 总览",
        "",
        "- run_id：locomo-preflight",
        "- 总体准确率：0/0 0.00%",
        "- 备注：模型预检失败：Insufficient Balance",
        "",
    ])


if __name__ == "__main__":
    unittest.main()
