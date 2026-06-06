#!/usr/bin/env python3
"""校验像素办公室员工八向移动 PNG 覆盖情况。"""

from __future__ import annotations

import sys
from pathlib import Path

try:
    from PIL import Image
except ImportError as exc:  # pragma: no cover - 由命令行环境决定
    raise SystemExit("缺少 Pillow，无法校验 PNG 边界") from exc


ROOT = Path(__file__).resolve().parents[1]
SPRITE_DIR = ROOT / "web" / "public" / "assets" / "office-sprites"
APPEARANCES = [f"style-{index:02d}" for index in range(1, 9)]
DIRECTIONS = ["n", "ne", "e", "se", "s", "sw", "w", "nw"]
EXPECTED_SIZE = (512, 512)
MIN_PADDING = 30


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


def main() -> int:
    errors: list[str] = []
    for appearance in APPEARANCES:
        present = 0
        for direction in DIRECTIONS:
            path = SPRITE_DIR / f"character-{appearance}-walking-{direction}.png"
            if not path.exists():
                errors.append(f"{appearance}: 缺少 {direction} 方向 PNG")
                continue
            try:
                left, top, right, bottom, padding = describe_png(path)
            except ValueError as exc:
                errors.append(f"{appearance}-{direction}: {exc}")
                continue
            present += 1
            print(f"{appearance}-{direction}: bbox=({left},{top},{right},{bottom}), padding={padding}px")
        print(f"{appearance}: {present}/8")
    if errors:
        print("\n缺失或不合格的八向移动 PNG：", file=sys.stderr)
        for error in errors:
            print(f"- {error}", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
