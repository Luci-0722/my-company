#!/usr/bin/env python3
from pathlib import Path

from PIL import Image, ImageDraw

OUT = Path(__file__).parent / "generated"
OUT.mkdir(parents=True, exist_ok=True)


def draw_sheet(path: Path, touch_edge: bool) -> None:
    image = Image.new("RGBA", (1536, 1792), (0, 0, 0, 0))
    draw = ImageDraw.Draw(image)
    for row in range(7):
        frames = 4 if row in (0, 4, 5, 6) else 6
        for column in range(frames):
            x0 = column * 256 + (0 if touch_edge and row == 5 and column == 0 else 80)
            y0 = row * 256 + 64
            draw.rectangle([x0, y0, x0 + 80, y0 + 150], fill=(120, 80, 40, 255))
    image.save(path)


draw_sheet(OUT / "valid-style-01-sheet.png", False)
draw_sheet(OUT / "invalid-touch-edge-sheet.png", True)
