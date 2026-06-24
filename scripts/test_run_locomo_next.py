#!/usr/bin/env python3
"""测试 LoCoMo 下一步复测执行入口。"""

from __future__ import annotations

import io
import os
import tempfile
import unittest
from contextlib import redirect_stderr
from contextlib import redirect_stdout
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

    def test_execute_runs_full_eval_command_when_no_rerun_command_exists(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            index = write_index(Path(tmp), "echo full-run", heading="### 下一步推荐主评测命令")
            calls: list[str] = []

            exit_code = run_locomo_next(
                index_path=index,
                execute=True,
                runner=lambda command: calls.append(command) or 0,
                refresher=lambda: calls.append("refresh"),
            )

            self.assertEqual(exit_code, 0)
            self.assertEqual(calls, ["echo full-run", "refresh"])

    def test_execute_fails_before_running_when_required_env_is_missing(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            index = write_index(Path(tmp), "NOCODE_MEMORY_LOCOMO_API_KEY=$DEEPSEEK_API_KEY echo run")
            calls: list[str] = []
            stdout = io.StringIO()
            stderr = io.StringIO()

            with redirect_stdout(stdout), redirect_stderr(stderr):
                exit_code = run_locomo_next(
                    index_path=index,
                    execute=True,
                    runner=lambda command: calls.append(command) or 0,
                    refresher=lambda: calls.append("refresh"),
                    env={},
                )

            self.assertEqual(exit_code, 2)
            self.assertEqual(calls, [])
            self.assertEqual(stdout.getvalue(), "")
            self.assertIn("缺少执行 LoCoMo 复测所需环境变量：DEEPSEEK_API_KEY", stderr.getvalue())

    def test_execute_runs_when_required_env_is_present(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            index = write_index(Path(tmp), "NOCODE_MEMORY_LOCOMO_API_KEY=$DEEPSEEK_API_KEY echo run")
            calls: list[str] = []

            exit_code = run_locomo_next(
                index_path=index,
                execute=True,
                runner=lambda command: calls.append(command) or 0,
                refresher=lambda: calls.append("refresh"),
                env={"DEEPSEEK_API_KEY": "set"},
            )

            self.assertEqual(exit_code, 0)
            self.assertEqual(calls, ["NOCODE_MEMORY_LOCOMO_API_KEY=$DEEPSEEK_API_KEY echo run", "refresh"])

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

    def test_execute_refreshes_after_failure_when_report_was_written(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            report = root / "locomo-rerun.md"
            index = write_index(root, f"NOCODE_MEMORY_LOCOMO_REPORT={report} go test ./internal/memoryruntime")
            calls: list[str] = []

            def runner(command: str) -> int:
                calls.append(command)
                report.write_text("# LoCoMo 长期记忆评测报告\n", encoding="utf-8")
                return 7

            exit_code = run_locomo_next(
                index_path=index,
                execute=True,
                runner=runner,
                refresher=lambda: calls.append("refresh"),
            )

            self.assertEqual(exit_code, 7)
            self.assertEqual(calls, [f"NOCODE_MEMORY_LOCOMO_REPORT={report} go test ./internal/memoryruntime", "refresh"])

    def test_execute_refreshes_after_failure_when_report_content_changes_without_mtime_change(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            report = root / "locomo-rerun.md"
            report.write_text("old report\n", encoding="utf-8")
            old_stat = report.stat()
            index = write_index(root, f"NOCODE_MEMORY_LOCOMO_REPORT={report} go test ./internal/memoryruntime")
            calls: list[str] = []

            def runner(command: str) -> int:
                calls.append(command)
                report.write_text("new report\n", encoding="utf-8")
                os.utime(report, (old_stat.st_atime, old_stat.st_mtime))
                return 7

            exit_code = run_locomo_next(
                index_path=index,
                execute=True,
                runner=runner,
                refresher=lambda: calls.append("refresh"),
            )

            self.assertEqual(exit_code, 7)
            self.assertEqual(calls, [f"NOCODE_MEMORY_LOCOMO_REPORT={report} go test ./internal/memoryruntime", "refresh"])


def write_index(root: Path, command: str, heading: str = "### 下一步推荐复测命令") -> Path:
    index = root / "locomo-index.md"
    index.write_text(
        "\n".join([
            "# LoCoMo 评测索引",
            "",
            heading,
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
