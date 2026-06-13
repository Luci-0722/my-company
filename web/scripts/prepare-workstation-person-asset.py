#!/usr/bin/env python3
"""把生图得到的绿色背景人物层整理成游戏可用的 512x512 透明 PNG。"""

from __future__ import annotations

import argparse
from pathlib import Path

from PIL import Image


CANVAS_SIZE = 512


def parse_args() -> argparse.Namespace:
    parser = argparse.ArgumentParser(description="整理工位独立人物层资产")
    parser.add_argument("--input", required=True, help="生图输出的绿色背景 PNG")
    parser.add_argument("--out", required=True, help="输出的透明 PNG")
    parser.add_argument("--target-height", type=int, default=340, help="人物主体归一化高度")
    parser.add_argument("--top", type=int, default=70, help="人物主体放入 512 画布后的顶部位置")
    parser.add_argument("--key-threshold", type=int, default=70, help="绿幕颜色距离阈值")
    return parser.parse_args()


def remove_green_background(image: Image.Image, threshold: int) -> Image.Image:
    rgba = image.convert("RGBA")
    pixels = rgba.load()
    width, height = rgba.size
    for y in range(height):
        for x in range(width):
            red, green, blue, alpha = pixels[x, y]
            is_green_key = green > 150 and green - red > threshold and green - blue > threshold
            if is_green_key:
                pixels[x, y] = (red, green, blue, 0)
            elif alpha:
                pixels[x, y] = (red, green, blue, 255)
    return rgba


def normalize_subject(image: Image.Image, target_height: int, top: int) -> Image.Image:
    bbox = image.getchannel("A").getbbox()
    if not bbox:
        raise SystemExit("输入图没有可见人物像素")
    subject = image.crop(bbox)
    scale = target_height / subject.height
    width = round(subject.width * scale)
    height = round(subject.height * scale)
    subject = subject.resize((width, height), Image.Resampling.LANCZOS)
    canvas = Image.new("RGBA", (CANVAS_SIZE, CANVAS_SIZE), (0, 0, 0, 0))
    canvas.alpha_composite(subject, ((CANVAS_SIZE - width) // 2, top))
    return canvas


def main() -> None:
    args = parse_args()
    source = Image.open(args.input)
    transparent = remove_green_background(source, args.key_threshold)
    output = normalize_subject(transparent, args.target_height, args.top)
    out_path = Path(args.out)
    out_path.parent.mkdir(parents=True, exist_ok=True)
    output.save(out_path)
    print(f"Wrote {out_path}")


if __name__ == "__main__":
    main()
