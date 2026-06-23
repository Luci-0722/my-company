#!/usr/bin/env python3
"""测试 LoCoMo 下一步复测执行入口。"""

from __future__ import annotations

import tempfile
import unittest
from pathlib import Path

from run_locomo_next import run_locomo_next


class RunLoCoMoNextTest(unittest.TestCase):
    def test_dry_run_prints_command_without_executing_or_refreshing(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            index = write_index(Path(tmp), "echo should-not-run")
            calls: list[str] = []

            exit_code = run_locomo_next(
                index_path=index,
                execute=False,
                runner=lambda command: calls.append(command) or 0,
                refresher=lambda: calls.append("refresh"),
            )

            self.assertEqual(exit_code, 0)
            self.assertEqual(calls, [])

    def test_execute_runs_command_and_refreshes_after_success(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            index = write_index(Path(tmp), "echo run")
            calls: list[str] = []

            exit_code = run_locomo_next(
                index_path=index,
                execute=True,
                runner=lambda command: calls.append(command) or 0,
                refresher=lambda: calls.append("refresh"),
            )

            self.assertEqual(exit_code, 0)
            self.assertEqual(calls, ["echo run", "refresh"])

    def test_execute_skips_refresh_after_failure(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            index = write_index(Path(tmp), "echo fail")
            calls: list[str] = []

            exit_code = run_locomo_next(
                index_path=index,
                execute=True,
                runner=lambda command: calls.append(command) or 7,
                refresher=lambda: calls.append("refresh"),
            )

            self.assertEqual(exit_code, 7)
            self.assertEqual(calls, ["echo fail"])


def write_index(root: Path, command: str) -> Path:
    index = root / "locomo-index.md"
    index.write_text(
        "\n".join([
            "# LoCoMo 评测索引",
            "",
            "### 下一步推荐复测命令",
            "",
            "```bash",
            command,
            "```",
            "",
        ]),
        encoding="utf-8",
    )
    return index


if __name__ == "__main__":
    unittest.main()
