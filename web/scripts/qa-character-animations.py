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
ALIAS_MANIFEST_PATH = REPO_ROOT / "web/src/utils/officeSpritePathAliases.generated.json"
SPRITE_ASSET_PREFIX = "/assets/office-sprites/"
KEY_ACTIONS = ("idle", "walk-s", "working", "drowsy", "scolded")


def load_asset_aliases() -> dict[str, str]:
    if not ALIAS_MANIFEST_PATH.exists():
        return {}
    return json.loads(ALIAS_MANIFEST_PATH.read_text(encoding="utf-8"))


def from_asset_path(asset_path: str) -> str:
    if asset_path.startswith(SPRITE_ASSET_PREFIX):
        return asset_path[len(SPRITE_ASSET_PREFIX):]
    return asset_path


def resolve_asset_path(asset_path: str, aliases: dict[str, str]) -> str:
    current = asset_path
    for _ in range(8):
        next_path = aliases.get(current)
        if not next_path or next_path == current:
            return current
        current = next_path
    return current


def resolve_asset_file(asset_path: str, aliases: dict[str, str]) -> Path:
    return ASSET_ROOT / from_asset_path(resolve_asset_path(asset_path, aliases))


def bbox_signature(image_path: Path) -> tuple[int, int, int, int]:
    alpha = Image.open(image_path).convert("RGBA").getchannel("A")
    bbox = alpha.getbbox()
    if not bbox:
        raise ValueError(f"{image_path} 是空图")
    left, top, right, bottom = bbox
    return left, top, right - left, bottom - top


def action_frames(appearance: str, action: str, aliases: dict[str, str]) -> list[str]:
    action_dir = CHARACTER_ROOT / appearance / action
    physical_frames = [
        f"{SPRITE_ASSET_PREFIX}characters/{appearance}/{action}/{frame.name}"
        for frame in action_dir.glob("*.png")
    ]
    action_prefix = f"{SPRITE_ASSET_PREFIX}characters/{appearance}/{action}/"
    alias_frames = [
        asset_path
        for asset_path in aliases
        if asset_path.startswith(action_prefix)
    ]
    return sorted(set(physical_frames + alias_frames))


def action_signature(appearance: str, action: str, aliases: dict[str, str]) -> tuple[tuple[int, int, int, int], ...]:
    frames = action_frames(appearance, action, aliases)
    if not frames:
        raise ValueError(f"{appearance} 缺少 {action} 动作帧")
    return tuple(bbox_signature(resolve_asset_file(frame, aliases)) for frame in frames)


def main() -> int:
    manifest = json.loads(MANIFEST_PATH.read_text(encoding="utf-8"))
    aliases = load_asset_aliases()
    appearances = sorted(manifest.keys())
    failed = False

    print(f"校验形象数: {len(appearances)}")
    for action in KEY_ACTIONS:
        groups: dict[tuple[tuple[int, int, int, int], ...], list[str]] = {}
        for appearance in appearances:
            signature = action_signature(appearance, action, aliases)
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
