#!/usr/bin/env python3
"""校验像素办公室角色 Q 版精灵表和四方向移动动画覆盖情况。"""

from __future__ import annotations

import json
import sys
from pathlib import Path
from typing import Any

try:
    from PIL import Image
except ImportError as exc:  # pragma: no cover - 由命令行环境决定
    raise SystemExit("缺少 Pillow，无法校验 PNG 边界") from exc


ROOT = Path(__file__).resolve().parents[1]
SPRITE_DIR = ROOT / "web" / "public" / "assets" / "office-sprites"
SHEET_DIR = SPRITE_DIR / "sheets"
APPEARANCES = [
    *[f"style-{index:02d}" for index in range(1, 9)],
    *[f"assistant-{index:02d}" for index in range(1, 5)],
    *[f"chairman-{index:02d}" for index in range(1, 4)],
]
WALK_ACTIONS = ["walk-s", "walk-w", "walk-n"]
EXPECTED_SIZE = (256, 256)
MIN_PADDING = 24


def load_json(path: Path) -> dict[str, Any]:
    with path.open("r", encoding="utf-8") as file:
        return json.load(file)


def describe_png(path: Path) -> tuple[int, int, int, int, int]:
    image = Image.open(path).convert("RGBA")
    if image.size != EXPECTED_SIZE:
        raise ValueError(f"尺寸不是 {EXPECTED_SIZE[0]}x{EXPECTED_SIZE[1]}，当前为 {image.size}")
    alpha = image.getchannel("A")
    bbox = alpha.getbbox()
    if not bbox:
        raise ValueError("没有非透明像素")
    left, top, right, bottom = bbox
    padding = min(left, top, image.width - right, image.height - bottom)
    if padding < MIN_PADDING:
        raise ValueError(f"透明安全边距不足 {MIN_PADDING}px，当前为 {padding}px")
    corners = [
        alpha.getpixel((0, 0)),
        alpha.getpixel((image.width - 1, 0)),
        alpha.getpixel((0, image.height - 1)),
        alpha.getpixel((image.width - 1, image.height - 1)),
    ]
    if any(corners):
        raise ValueError("画布角落不是透明像素")
    return left, top, right, bottom, padding


def character_state_from_key(key: str) -> str:
    rest = key.split("-", 3)[3]
    if rest.startswith("walk-"):
        return "-".join(rest.split("-")[:2])
    return rest.split("-")[0]


def character_frame_path(appearance: str, key: str) -> Path:
    return SPRITE_DIR / "characters" / appearance / character_state_from_key(key) / f"{key}.png"


def main() -> int:
    errors: list[str] = []
    frontend_manifest = load_json(SPRITE_DIR / "character-animation-manifest.json")
    for appearance in APPEARANCES:
        sheet_manifest_path = SHEET_DIR / f"character-{appearance}-sheet.json"
        sheet_path = SHEET_DIR / f"character-{appearance}-sheet.png"
        if not sheet_manifest_path.exists():
            errors.append(f"{appearance}: 缺少 sheet manifest")
            continue
        if not sheet_path.exists():
            errors.append(f"{appearance}: 缺少 sheet PNG")
            continue
        sheet_manifest = load_json(sheet_manifest_path)
        if sheet_manifest.get("appearance") != appearance:
            errors.append(f"{appearance}: sheet manifest appearance 不匹配")
            continue
        actions = frontend_manifest.get(appearance, {})
        walk_e = actions.get("walk-e")
        walk_w = actions.get("walk-w")
        if not walk_e or not walk_e.get("flipX") or walk_e.get("keys") != walk_w.get("keys"):
            errors.append(f"{appearance}: walk-e 必须镜像 walk-w")
        for action in WALK_ACTIONS:
            config = actions.get(action)
            if not config:
                errors.append(f"{appearance}: 缺少 {action} 动画")
                continue
            keys = config.get("keys", [])
            if len(keys) != 6:
                errors.append(f"{appearance}-{action}: 需要 6 帧，当前 {len(keys)} 帧")
                continue
            for key in keys:
                path = character_frame_path(appearance, key)
                if not path.exists():
                    errors.append(f"{appearance}-{action}: 缺少导出帧 {key}.png")
                    continue
                try:
                    describe_png(path)
                except ValueError as exc:
                    errors.append(f"{key}: {exc}")
        print(f"{appearance}: Q 版移动动画覆盖完成")
    if errors:
        print("\n缺失或不合格的 Q 版移动动画：", file=sys.stderr)
        for error in errors:
            print(f"- {error}", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
