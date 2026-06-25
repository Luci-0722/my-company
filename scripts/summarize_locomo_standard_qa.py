#!/usr/bin/env python3
"""汇总 LoCoMo-QA 标准评测 JSONL 结果。"""

from __future__ import annotations

import argparse
import json
from collections import defaultdict
from pathlib import Path
from typing import Any


def load_rows(path: Path) -> list[dict[str, Any]]:
    rows: list[dict[str, Any]] = []
    with path.open("r", encoding="utf-8") as handle:
        for line_number, line in enumerate(handle, start=1):
            line = line.strip()
            if not line:
                continue
            try:
                rows.append(json.loads(line))
            except json.JSONDecodeError as exc:
                raise SystemExit(f"{path}:{line_number} 不是合法 JSONL：{exc}") from exc
    return rows


def ratio(pass_count: int, total: int) -> str:
    if total <= 0:
        return "0/0 0.00%"
    return f"{pass_count}/{total} {pass_count * 100 / total:.2f}%"


def average_f1(rows: list[dict[str, Any]]) -> float:
    if not rows:
        return 0.0
    return sum(row_f1(row) for row in rows) * 100 / len(rows)


def row_f1(row: dict[str, Any]) -> float:
    return float(row.get("official_f1", row.get("token_f1") or 0) or 0)


def render_summary(rows: list[dict[str, Any]], max_failures: int) -> str:
    exact_matches = sum(1 for row in rows if bool(row.get("exact_match")))
    errors = [row for row in rows if str(row.get("error") or "").strip()]
    by_category: dict[str, list[dict[str, Any]]] = defaultdict(list)
    for row in rows:
        by_category[str(row.get("category_label") or "unknown")].append(row)

    lines: list[str] = [
        "# LoCoMo Standard QA JSONL 汇总",
        "",
        "## 总览",
        "",
        f"- 总题数：{len(rows)}",
        f"- exact_match：{ratio(exact_matches, len(rows))}",
        f"- official_f1：{average_f1(rows):.2f}%",
        f"- 运行错误：{len(errors)}",
    ]
    if rows:
        lines.extend(
            [
                f"- run_id：{rows[0].get('run_id') or 'unknown'}",
                f"- git_commit：{rows[0].get('git_commit') or 'unknown'}",
                f"- dataset_sha256：{rows[0].get('dataset_sha256') or 'unknown'}",
                f"- model：{rows[0].get('model') or 'unknown'}",
            ]
        )

    lines.extend(["", "## 分类指标", ""])
    for category in sorted(by_category):
        category_rows = by_category[category]
        category_em = sum(1 for row in category_rows if bool(row.get("exact_match")))
        lines.append(f"- {category}：EM {ratio(category_em, len(category_rows))} / F1 {average_f1(category_rows):.2f}%")

    low_score_rows = sorted(
        rows,
        key=lambda row: (
            1 if str(row.get("error") or "").strip() else 0,
            row_f1(row),
            str(row.get("sample_id") or ""),
            str(row.get("question") or ""),
        ),
    )
    failures = [
        row
        for row in low_score_rows
        if str(row.get("error") or "").strip() or not bool(row.get("exact_match"))
    ][:max_failures]
    lines.extend(["", "## 低分与失败样本", ""])
    if not failures:
        lines.append("- 无")
    for index, row in enumerate(failures, start=1):
        lines.extend(
            [
                f"### {index:02d} {row.get('question') or ''}",
                "",
                f"- 样本：{row.get('sample_id') or ''}",
                f"- 类型：{row.get('category_label') or 'unknown'}",
                f"- 标准答案：{row.get('answer') or ''}",
                f"- 预测答案：{row.get('prediction') or '空'}",
                f"- exact_match：{bool(row.get('exact_match'))}",
                f"- official_f1：{row_f1(row):.4f}",
            ]
        )
        error = str(row.get("error") or "").strip()
        if error:
            lines.append(f"- 错误：{error}")
        lines.append("")
    return "\n".join(lines).rstrip() + "\n"


def main() -> None:
    parser = argparse.ArgumentParser(description="汇总 LoCoMo-QA 标准评测 JSONL 结果")
    parser.add_argument("jsonl", type=Path, help="NOCODE_MEMORY_LOCOMO_RESULTS_JSONL 生成的结果文件")
    parser.add_argument("--max-failures", type=int, default=30, help="最多展示多少条低分或失败样本")
    parser.add_argument("--output", type=Path, help="可选，把 markdown 汇总写入指定文件")
    args = parser.parse_args()

    rows = load_rows(args.jsonl)
    summary = render_summary(rows, max(args.max_failures, 0))
    if args.output:
        args.output.parent.mkdir(parents=True, exist_ok=True)
        args.output.write_text(summary, encoding="utf-8")
        return
    print(summary, end="")


if __name__ == "__main__":
    main()
