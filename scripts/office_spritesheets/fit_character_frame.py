#!/usr/bin/env python3
import argparse
from pathlib import Path

from PIL import Image


def alpha_bbox(image: Image.Image) -> tuple[int, int, int, int] | None:
    return image.getchannel("A").point(lambda alpha: 255 if alpha > 8 else 0).getbbox()


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--input", required=True)
    parser.add_argument("--out", required=True)
    parser.add_argument("--canvas-size", type=int, default=256)
    parser.add_argument("--target-height", type=int, default=198)
    parser.add_argument("--target-bottom", type=int, default=226)
    parser.add_argument("--min-padding", type=int, default=24)
    args = parser.parse_args()

    source = Image.open(args.input).convert("RGBA")
    bbox = alpha_bbox(source)
    if bbox is None:
        raise ValueError("输入图片没有非透明像素")

    subject = source.crop(bbox)
    target_width = round(subject.width * args.target_height / subject.height)
    if target_width > args.canvas_size - args.min_padding * 2:
        target_width = args.canvas_size - args.min_padding * 2
        target_height = round(subject.height * target_width / subject.width)
    else:
        target_height = args.target_height

    subject = subject.resize((target_width, target_height), Image.Resampling.LANCZOS)
    output = Image.new("RGBA", (args.canvas_size, args.canvas_size), (0, 0, 0, 0))
    x = (args.canvas_size - target_width) // 2
    y = args.target_bottom - target_height
    output.alpha_composite(subject, (x, y))

    out_path = Path(args.out)
    out_path.parent.mkdir(parents=True, exist_ok=True)
    output.save(out_path)

    out_bbox = alpha_bbox(output)
    if out_bbox is None:
        raise ValueError("输出图片没有非透明像素")
    left, top, right, bottom = out_bbox
    safe_padding = min(left, top, args.canvas_size - right, args.canvas_size - bottom)
    print(f"输出完成: {out_path}")
    print(f"bbox={out_bbox} safe_padding={safe_padding}px height={bottom - top}px")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
