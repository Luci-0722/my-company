#!/usr/bin/env python3
"""分批运行 LoCoMo-QA 标准评测。"""

from __future__ import annotations

import argparse
import json
import os
import re
import shlex
import subprocess
import sys
from datetime import datetime, timezone
from pathlib import Path


def shell_env_value(value: str) -> str:
    if value == "$DEEPSEEK_API_KEY":
        return value
    return shlex.quote(value)


def render_command(env: dict[str, str], timeout_minutes: int) -> str:
    keys = [
        "NOCODE_MEMORY_LOCOMO_STANDARD_QA",
        "NOCODE_MEMORY_LOCOMO_BASE_URL",
        "NOCODE_MEMORY_LOCOMO_API_KEY",
        "NOCODE_MEMORY_LOCOMO_MODEL",
        "NOCODE_MEMORY_LOCOMO_SAMPLE_OFFSET",
        "NOCODE_MEMORY_LOCOMO_SAMPLE_LIMIT",
        "NOCODE_MEMORY_LOCOMO_QA_OFFSET",
        "NOCODE_MEMORY_LOCOMO_QA_LIMIT",
        "NOCODE_MEMORY_LOCOMO_MESSAGE_LIMIT",
        "NOCODE_MEMORY_LOCOMO_REPORT",
        "NOCODE_MEMORY_LOCOMO_RESULTS_JSONL",
        "NOCODE_MEMORY_LOCOMO_TIMEOUT_MINUTES",
    ]
    parts = [f"{key}={shell_env_value(env[key])}" for key in keys if key in env and env[key] != ""]
    parts.append(
        "go test ./internal/memoryruntime "
        "-run TestMemoryLoCoMoStandardQAWithConfiguredModel "
        f"-count=1 -timeout={timeout_minutes}m"
    )
    return " \\\n".join(parts)


def batch_ranges(sample_offset: int, sample_count: int, batch_size: int) -> list[tuple[int, int]]:
    if sample_count <= 0:
        raise SystemExit("--sample-count 必须大于 0；LoCoMo locomo10 默认填 10")
    if batch_size <= 0:
        raise SystemExit("--batch-size 必须大于 0")
    ranges: list[tuple[int, int]] = []
    end = sample_offset + sample_count
    current = sample_offset
    while current < end:
        limit = min(batch_size, end - current)
        ranges.append((current, limit))
        current += limit
    return ranges


def safe_name(value: str) -> str:
    value = re.sub(r"[^A-Za-z0-9_.-]+", "-", value.strip())
    return value.strip("-") or "batch"


def load_manifest(path: Path) -> list[dict[str, int | str]]:
    with path.open("r", encoding="utf-8") as handle:
        data = json.load(handle)
    slices = data.get("slices") if isinstance(data, dict) else data
    if not isinstance(slices, list) or not slices:
        raise SystemExit("--manifest 必须是非空 JSON 数组，或包含 slices 数组的 JSON 对象")
    batches: list[dict[str, int | str]] = []
    for index, item in enumerate(slices, start=1):
        if not isinstance(item, dict):
            raise SystemExit(f"manifest 第 {index} 项不是对象")
        sample_offset = int(item.get("sample_offset", item.get("sampleOffset", 0)))
        sample_limit = int(item.get("sample_limit", item.get("sampleLimit", 1)))
        qa_offset = int(item.get("qa_offset", item.get("qaOffset", 0)))
        qa_limit = int(item.get("qa_limit", item.get("qaLimit", 0)))
        if sample_offset < 0 or sample_limit <= 0 or qa_offset < 0 or qa_limit < 0:
            raise SystemExit(f"manifest 第 {index} 项范围不合法")
        batches.append(
            {
                "label": str(item.get("label") or f"slice-{index:02d}"),
                "sample_offset": sample_offset,
                "sample_limit": sample_limit,
                "qa_offset": qa_offset,
                "qa_limit": qa_limit,
            }
        )
    return batches


def default_batches(sample_offset: int, sample_count: int, batch_size: int, qa_offset: int, qa_limit: int) -> list[dict[str, int | str]]:
    return [
        {
            "label": f"sample-{offset:02d}",
            "sample_offset": offset,
            "sample_limit": limit,
            "qa_offset": qa_offset,
            "qa_limit": qa_limit,
        }
        for offset, limit in batch_ranges(sample_offset, sample_count, batch_size)
    ]


def batch_paths(output_dir: Path, batch: dict[str, int | str]) -> tuple[Path, Path]:
    offset = int(batch["sample_offset"])
    limit = int(batch["sample_limit"])
    qa_offset = int(batch["qa_offset"])
    qa_limit = int(batch["qa_limit"])
    name = f"batch-sample-{offset:02d}-limit-{limit:02d}"
    if qa_offset > 0 or qa_limit > 0:
        name += f"-qa-{qa_offset:03d}-limit-{qa_limit:03d}"
    label = safe_name(str(batch.get("label") or ""))
    if label and label != f"sample-{offset:02d}":
        name += "-" + label
    return output_dir / f"{name}.md", output_dir / f"{name}.jsonl"


def merge_jsonl(batch_jsonls: list[Path], output: Path) -> int:
    output.parent.mkdir(parents=True, exist_ok=True)
    seen: set[tuple[str, str]] = set()
    count = 0
    with output.open("w", encoding="utf-8") as out:
        for path in batch_jsonls:
            if not path.exists():
                continue
            with path.open("r", encoding="utf-8") as handle:
                for line in handle:
                    line = line.strip()
                    if not line:
                        continue
                    # 不解析完整结构也能保留原始逐题结果；去重只防止 resume 后重复合并。
                    key = (path.name, line)
                    if key in seen:
                        continue
                    seen.add(key)
                    out.write(line + "\n")
                    count += 1
    return count


def run_summary(repo_root: Path, jsonl: Path, output: Path) -> None:
    subprocess.run(
        [
            sys.executable,
            str(repo_root / "scripts" / "summarize_locomo_standard_qa.py"),
            str(jsonl),
            "--output",
            str(output),
        ],
        check=True,
        cwd=repo_root,
    )


def main() -> None:
    parser = argparse.ArgumentParser(description="分批运行 LoCoMo-QA 标准评测")
    parser.add_argument("--sample-offset", type=int, default=0, help="起始 sample offset")
    parser.add_argument("--sample-count", type=int, default=10, help="要评测的 sample 数；locomo10 默认 10")
    parser.add_argument("--batch-size", type=int, default=1, help="每批 sample 数")
    parser.add_argument("--qa-offset", type=int, default=0, help="QA offset；标准全量保持 0")
    parser.add_argument("--qa-limit", type=int, default=0, help="QA limit；标准全量保持 0")
    parser.add_argument("--manifest", type=Path, help="可选，按 JSON manifest 固定运行多个 sample/QA 切片")
    parser.add_argument("--message-limit", type=int, default=0, help="message limit；标准全量保持 0")
    parser.add_argument("--timeout-minutes", type=int, default=180, help="单批 go test 超时时间")
    parser.add_argument("--model", default=os.environ.get("NOCODE_MEMORY_LOCOMO_MODEL", "deepseek-v4-flash"))
    parser.add_argument("--base-url", default=os.environ.get("NOCODE_MEMORY_LOCOMO_BASE_URL", "https://api.deepseek.com/v1"))
    parser.add_argument("--output-dir", type=Path, default=Path("docs/memory-evaluation/locomo-standard-qa-runs"))
    parser.add_argument("--run-name", default=datetime.now(timezone.utc).strftime("run-%Y%m%dT%H%M%SZ"))
    parser.add_argument("--resume", action="store_true", help="跳过已经存在且非空的 batch JSONL")
    parser.add_argument("--dry-run", action="store_true", help="只打印命令，不执行")
    args = parser.parse_args()

    repo_root = Path(__file__).resolve().parents[1]
    run_dir = (repo_root / args.output_dir / args.run_name).resolve()
    run_dir.mkdir(parents=True, exist_ok=True)

    api_key = os.environ.get("NOCODE_MEMORY_LOCOMO_API_KEY") or os.environ.get("DEEPSEEK_API_KEY")
    if not api_key and not args.dry_run:
        raise SystemExit("缺少 NOCODE_MEMORY_LOCOMO_API_KEY 或 DEEPSEEK_API_KEY")

    if args.manifest:
        manifest_path = (repo_root / args.manifest).resolve() if not args.manifest.is_absolute() else args.manifest
        batches = load_manifest(manifest_path)
    else:
        batches = default_batches(args.sample_offset, args.sample_count, args.batch_size, args.qa_offset, args.qa_limit)
    batch_jsonls: list[Path] = []
    for batch in batches:
        sample_offset = int(batch["sample_offset"])
        sample_limit = int(batch["sample_limit"])
        qa_offset = int(batch["qa_offset"])
        qa_limit = int(batch["qa_limit"])
        report_path, jsonl_path = batch_paths(run_dir, batch)
        batch_jsonls.append(jsonl_path)
        if args.resume and jsonl_path.exists() and jsonl_path.stat().st_size > 0:
            print(
                "skip existing batch: "
                f"sample_offset={sample_offset} sample_limit={sample_limit} "
                f"qa_offset={qa_offset} qa_limit={qa_limit} jsonl={jsonl_path}"
            )
            continue
        if jsonl_path.exists() and not args.resume:
            jsonl_path.unlink()
        env = os.environ.copy()
        env.update(
            {
                "NOCODE_MEMORY_LOCOMO_STANDARD_QA": "1",
                "NOCODE_MEMORY_LOCOMO_BASE_URL": args.base_url,
                "NOCODE_MEMORY_LOCOMO_API_KEY": api_key or "$DEEPSEEK_API_KEY",
                "NOCODE_MEMORY_LOCOMO_MODEL": args.model,
                "NOCODE_MEMORY_LOCOMO_SAMPLE_OFFSET": str(sample_offset),
                "NOCODE_MEMORY_LOCOMO_SAMPLE_LIMIT": str(sample_limit),
                "NOCODE_MEMORY_LOCOMO_QA_OFFSET": str(qa_offset),
                "NOCODE_MEMORY_LOCOMO_QA_LIMIT": str(qa_limit),
                "NOCODE_MEMORY_LOCOMO_MESSAGE_LIMIT": str(args.message_limit),
                "NOCODE_MEMORY_LOCOMO_REPORT": str(report_path),
                "NOCODE_MEMORY_LOCOMO_RESULTS_JSONL": str(jsonl_path),
                "NOCODE_MEMORY_LOCOMO_TIMEOUT_MINUTES": str(args.timeout_minutes),
            }
        )
        display_env = env.copy()
        display_env["NOCODE_MEMORY_LOCOMO_API_KEY"] = "$DEEPSEEK_API_KEY"
        print(
            f"\n# batch sample_offset={sample_offset} sample_limit={sample_limit} "
            f"qa_offset={qa_offset} qa_limit={qa_limit} label={batch.get('label')}"
        )
        print(render_command(display_env, args.timeout_minutes))
        if args.dry_run:
            continue
        subprocess.run(
            [
                "go",
                "test",
                "./internal/memoryruntime",
                "-run",
                "TestMemoryLoCoMoStandardQAWithConfiguredModel",
                "-count=1",
                f"-timeout={args.timeout_minutes}m",
            ],
            cwd=repo_root,
            env=env,
            check=True,
        )

    if args.dry_run:
        return
    merged_jsonl = run_dir / "locomo-standard-qa-results.jsonl"
    merged_count = merge_jsonl(batch_jsonls, merged_jsonl)
    summary_path = run_dir / "locomo-standard-qa-summary.md"
    run_summary(repo_root, merged_jsonl, summary_path)
    print(f"\nmerged {merged_count} QA rows: {merged_jsonl}")
    print(f"summary: {summary_path}")


if __name__ == "__main__":
    main()
