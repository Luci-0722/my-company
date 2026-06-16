#!/usr/bin/env python3
"""校验 Q 版角色动作资源是否齐全，且关键动作签名在不同形象之间不重复。"""

from __future__ import annotations

import json
import sys
from pathlib import Path

from PIL import Image


REPO_ROOT = Path(__file__).resolve().parents[2]
ASSET_ROOT = REPO_ROOT / "web/public/assets/office-sprites"
CHARACTER_ROOT = ASSET_ROOT / "characters"
MANIFEST_PATH = ASSET_ROOT / "character-animation-manifest.json"
KEY_ACTIONS = ("idle", "walk-s", "working", "drowsy", "scolded")


def bbox_signature(image_path: Path) -> tuple[int, int, int, int]:
    alpha = Image.open(image_path).convert("RGBA").getchannel("A")
    bbox = alpha.getbbox()
    if not bbox:
        raise ValueError(f"{image_path} 是空图")
    left, top, right, bottom = bbox
    return left, top, right - left, bottom - top


def action_signature(appearance: str, action: str) -> tuple[tuple[int, int, int, int], ...]:
    action_dir = CHARACTER_ROOT / appearance / action
    frames = sorted(action_dir.glob("*.png"))
    if not frames:
        raise ValueError(f"{appearance} 缺少 {action} 动作帧")
    return tuple(bbox_signature(frame) for frame in frames)


def main() -> int:
    manifest = json.loads(MANIFEST_PATH.read_text(encoding="utf-8"))
    appearances = sorted(manifest.keys())
    failed = False

    print(f"校验形象数: {len(appearances)}")
    for action in KEY_ACTIONS:
        groups: dict[tuple[tuple[int, int, int, int], ...], list[str]] = {}
        for appearance in appearances:
            signature = action_signature(appearance, action)
            groups.setdefault(signature, []).append(appearance)
        duplicates = [apps for apps in groups.values() if len(apps) > 1]
        print(f"{action}: {len(groups)} 组签名, 重复组 {len(duplicates)}")
        for apps in duplicates:
            failed = True
            print(f"  重复: {', '.join(apps)}")

    if failed:
        print("角色动作校验失败")
        return 1

    print("角色动作校验通过")
    return 0


if __name__ == "__main__":
    sys.exit(main())
