#!/usr/bin/env python3
"""测试 LoCoMo 评测索引脚本。"""

from __future__ import annotations

import unittest
from pathlib import Path

from compare_locomo_reports import Report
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


def make_report(name: str, total: int, notes: str = "", percent: float | None = None) -> Report:
    return Report(
        path=Path("docs/memory-evaluation") / name,
        passed=total,
        total=total,
        percent=percent if percent is not None else (100.0 if total else 0.0),
        overview={"备注": notes} if notes else {},
        categories={},
        items={},
    )


if __name__ == "__main__":
    unittest.main()
