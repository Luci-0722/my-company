#!/usr/bin/env python3

"""把宣传片标题和双行字幕渲染成透明 PNG。"""

from __future__ import annotations

import argparse
from pathlib import Path

from PIL import Image, ImageDraw, ImageFont


WIDTH = 1080
HEIGHT = 1920
FONT_PATH = "/System/Library/Fonts/STHeiti Medium.ttc"


def fit_font(draw: ImageDraw.ImageDraw, text: str, initial_size: int, max_width: int) -> ImageFont.FreeTypeFont:
    size = initial_size
    while size > 36:
        font = ImageFont.truetype(FONT_PATH, size)
        box = draw.textbbox((0, 0), text, font=font)
        if box[2] - box[0] <= max_width:
            return font
        size -= 2
    return ImageFont.truetype(FONT_PATH, size)


def draw_centered_text(
    draw: ImageDraw.ImageDraw,
    position: tuple[int, int],
    text: str,
    font: ImageFont.FreeTypeFont,
    spacing: int = 4,
) -> None:
    shadow_position = (position[0] + 3, position[1] + 3)
    draw.multiline_text(
        shadow_position,
        text,
        font=font,
        fill=(0, 0, 0, 205),
        anchor="mm",
        align="center",
        spacing=spacing,
    )
    draw.multiline_text(
        position,
        text,
        font=font,
        fill=(255, 255, 255, 255),
        anchor="mm",
        align="center",
        spacing=spacing,
    )


def main() -> None:
    parser = argparse.ArgumentParser()
    parser.add_argument("--title", required=True)
    parser.add_argument("--caption", required=True)
    parser.add_argument("--caption-y", type=int, default=1510)
    parser.add_argument("--out", required=True)
    args = parser.parse_args()

    image = Image.new("RGBA", (WIDTH, HEIGHT), (0, 0, 0, 0))
    draw = ImageDraw.Draw(image)

    draw.rounded_rectangle((55, 105, 1025, 295), radius=30, fill=(11, 23, 34, 220))
    title_font = fit_font(draw, args.title, 62, 900)
    draw_centered_text(draw, (WIDTH // 2, 200), args.title, title_font)

    caption_bottom = args.caption_y + 245
    draw.rounded_rectangle((55, args.caption_y, 1025, caption_bottom), radius=30, fill=(11, 23, 34, 220))
    caption_font = fit_font(draw, max(args.caption.splitlines(), key=len), 47, 900)
    draw_centered_text(
        draw,
        (WIDTH // 2, args.caption_y + 122),
        args.caption,
        caption_font,
        spacing=18,
    )

    output = Path(args.out)
    output.parent.mkdir(parents=True, exist_ok=True)
    image.save(output)


if __name__ == "__main__":
    main()
