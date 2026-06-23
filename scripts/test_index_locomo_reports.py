#!/usr/bin/env python3
"""测试 LoCoMo 评测索引脚本。"""

from __future__ import annotations

import unittest
from pathlib import Path

from compare_locomo_reports import Report
from index_locomo_reports import filter_reports_by_completed_min_total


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


def make_report(name: str, total: int, notes: str = "") -> Report:
    return Report(
        path=Path(name),
        passed=total,
        total=total,
        percent=100.0 if total else 0.0,
        overview={"备注": notes} if notes else {},
        categories={},
        items={},
    )


if __name__ == "__main__":
    unittest.main()
