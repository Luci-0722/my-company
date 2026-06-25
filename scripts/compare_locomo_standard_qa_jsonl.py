#!/usr/bin/env python3
"""对比两次 LoCoMo-QA 标准评测 JSONL 结果。"""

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


def row_key(row: dict[str, Any]) -> tuple[str, str]:
    return str(row.get("sample_id") or ""), str(row.get("question") or "")


def index_rows(rows: list[dict[str, Any]]) -> dict[tuple[str, str], dict[str, Any]]:
    indexed: dict[tuple[str, str], dict[str, Any]] = {}
    for row in rows:
        key = row_key(row)
        if key == ("", ""):
            continue
        indexed[key] = row
    return indexed


def average_f1(rows: list[dict[str, Any]]) -> float:
    if not rows:
        return 0.0
    return sum(row_f1(row) for row in rows) * 100 / len(rows)


def row_f1(row: dict[str, Any]) -> float:
    return float(row.get("official_f1", row.get("token_f1") or 0) or 0)


def em_percent(rows: list[dict[str, Any]]) -> float:
    if not rows:
        return 0.0
    return sum(1 for row in rows if bool(row.get("exact_match"))) * 100 / len(rows)


def ratio(pass_count: int, total: int) -> str:
    if total <= 0:
        return "0/0 0.00%"
    return f"{pass_count}/{total} {pass_count * 100 / total:.2f}%"


def render_row_change(label: str, before: dict[str, Any], after: dict[str, Any]) -> list[str]:
    before_f1 = row_f1(before)
    after_f1 = row_f1(after)
    before_em = bool(before.get("exact_match"))
    after_em = bool(after.get("exact_match"))
    sample_id, question = row_key(after)
    return [
        f"### {label} {question}",
        "",
        f"- 样本：{sample_id}",
        f"- 类型：{after.get('category_label') or before.get('category_label') or 'unknown'}",
        f"- 标准答案：{after.get('answer') or before.get('answer') or ''}",
        f"- before：EM {before_em} / F1 {before_f1:.4f} / `{before.get('prediction') or '空'}`",
        f"- after：EM {after_em} / F1 {after_f1:.4f} / `{after.get('prediction') or '空'}`",
        "",
    ]


def category_summary(rows: list[dict[str, Any]]) -> dict[str, tuple[int, int, float]]:
    grouped: dict[str, list[dict[str, Any]]] = defaultdict(list)
    for row in rows:
        grouped[str(row.get("category_label") or "unknown")].append(row)
    out: dict[str, tuple[int, int, float]] = {}
    for category, category_rows in grouped.items():
        matches = sum(1 for row in category_rows if bool(row.get("exact_match")))
        out[category] = (matches, len(category_rows), average_f1(category_rows))
    return out


def render_comparison(before_rows: list[dict[str, Any]], after_rows: list[dict[str, Any]], max_items: int) -> str:
    before_index = index_rows(before_rows)
    after_index = index_rows(after_rows)
    common_keys = sorted(set(before_index) & set(after_index))
    before_common = [before_index[key] for key in common_keys]
    after_common = [after_index[key] for key in common_keys]
    before_em = sum(1 for row in before_common if bool(row.get("exact_match")))
    after_em = sum(1 for row in after_common if bool(row.get("exact_match")))

    lines: list[str] = [
        "# LoCoMo Standard QA JSONL 对比",
        "",
        "## 总览",
        "",
        f"- before 总题数：{len(before_rows)}",
        f"- after 总题数：{len(after_rows)}",
        f"- 可对比题数：{len(common_keys)}",
        f"- before EM：{ratio(before_em, len(before_common))}",
        f"- after EM：{ratio(after_em, len(after_common))}",
        f"- before Official F1：{average_f1(before_common):.2f}%",
        f"- after Official F1：{average_f1(after_common):.2f}%",
        f"- EM delta：{em_percent(after_common) - em_percent(before_common):+.2f}pp",
        f"- Official F1 delta：{average_f1(after_common) - average_f1(before_common):+.2f}pp",
    ]

    before_categories = category_summary(before_common)
    after_categories = category_summary(after_common)
    lines.extend(["", "## 分类对比", ""])
    for category in sorted(set(before_categories) | set(after_categories)):
        before_match, before_total, before_f1 = before_categories.get(category, (0, 0, 0.0))
        after_match, after_total, after_f1 = after_categories.get(category, (0, 0, 0.0))
        lines.append(
            f"- {category}：EM {ratio(before_match, before_total)} -> {ratio(after_match, after_total)} / "
            f"F1 {before_f1:.2f}% -> {after_f1:.2f}%"
        )

    changes: list[tuple[float, tuple[str, str], dict[str, Any], dict[str, Any]]] = []
    for key in common_keys:
        before = before_index[key]
        after = after_index[key]
        before_score = row_f1(before)
        after_score = row_f1(after)
        before_em_score = 1.0 if bool(before.get("exact_match")) else 0.0
        after_em_score = 1.0 if bool(after.get("exact_match")) else 0.0
        delta = (after_em_score - before_em_score) + (after_score - before_score)
        changes.append((delta, key, before, after))

    regressions = [item for item in changes if item[0] < -1e-9]
    improvements = [item for item in changes if item[0] > 1e-9]
    regressions.sort(key=lambda item: (item[0], item[1]))
    improvements.sort(key=lambda item: (-item[0], item[1]))

    lines.extend(["", "## 退化样本", ""])
    if not regressions:
        lines.append("- 无")
    for index, (_, _, before, after) in enumerate(regressions[:max_items], start=1):
        lines.extend(render_row_change(f"{index:02d}", before, after))

    lines.extend(["", "## 改进样本", ""])
    if not improvements:
        lines.append("- 无")
    for index, (_, _, before, after) in enumerate(improvements[:max_items], start=1):
        lines.extend(render_row_change(f"{index:02d}", before, after))

    missing_after = sorted(set(before_index) - set(after_index))
    new_after = sorted(set(after_index) - set(before_index))
    if missing_after or new_after:
        lines.extend(["", "## 题目集合差异", ""])
        if missing_after:
            lines.append("- after 缺少：" + "；".join(f"{sample} {question}" for sample, question in missing_after[:max_items]))
        if new_after:
            lines.append("- after 新增：" + "；".join(f"{sample} {question}" for sample, question in new_after[:max_items]))

    return "\n".join(lines).rstrip() + "\n"


def main() -> None:
    parser = argparse.ArgumentParser(description="对比两次 LoCoMo-QA 标准评测 JSONL 结果")
    parser.add_argument("before", type=Path, help="优化前 JSONL")
    parser.add_argument("after", type=Path, help="优化后 JSONL")
    parser.add_argument("--max-items", type=int, default=30, help="最多展示多少条改进/退化样本")
    parser.add_argument("--output", type=Path, help="可选，把 markdown 对比写入指定文件")
    args = parser.parse_args()

    report = render_comparison(load_rows(args.before), load_rows(args.after), max(args.max_items, 0))
    if args.output:
        args.output.parent.mkdir(parents=True, exist_ok=True)
        args.output.write_text(report, encoding="utf-8")
        return
    print(report, end="")


if __name__ == "__main__":
    main()
