#!/usr/bin/env python3
import argparse
from collections import deque
from pathlib import Path

from PIL import Image

FRAMES_BY_ROW = {0: 4, 1: 6, 2: 6, 3: 6, 4: 4, 5: 4, 6: 4}


def remove_background_and_noise(cell: Image.Image) -> Image.Image:
    cell = cell.convert("RGBA")
    pixels = cell.load()
    width, height = cell.size
    for y in range(height):
        for x in range(width):
            red, green, blue, alpha = pixels[x, y]
            is_green = green > 110 and green > red * 1.35 and green > blue * 1.35
            is_light_guide = red > 220 and green > 220 and blue > 210 and max(red, green, blue) - min(red, green, blue) < 40
            if alpha == 0 or is_green or is_light_guide:
                pixels[x, y] = (0, 0, 0, 0)
    return keep_largest_component(cell)


def keep_largest_component(image: Image.Image) -> Image.Image:
    alpha = image.getchannel("A")
    width, height = image.size
    seen: set[tuple[int, int]] = set()
    best: list[tuple[int, int]] = []
    for y in range(height):
        for x in range(width):
            if (x, y) in seen or alpha.getpixel((x, y)) == 0:
                continue
            queue: deque[tuple[int, int]] = deque([(x, y)])
            seen.add((x, y))
            component: list[tuple[int, int]] = []
            while queue:
                current_x, current_y = queue.popleft()
                component.append((current_x, current_y))
                for next_x, next_y in ((current_x + 1, current_y), (current_x - 1, current_y), (current_x, current_y + 1), (current_x, current_y - 1)):
                    if next_x < 0 or next_y < 0 or next_x >= width or next_y >= height or (next_x, next_y) in seen:
                        continue
                    if alpha.getpixel((next_x, next_y)) == 0:
                        continue
                    seen.add((next_x, next_y))
                    queue.append((next_x, next_y))
            if len(component) > len(best):
                best = component
    if not best:
        return Image.new("RGBA", image.size, (0, 0, 0, 0))
    keep = set(best)
    pixels = image.load()
    for y in range(height):
        for x in range(width):
            if (x, y) not in keep:
                pixels[x, y] = (0, 0, 0, 0)
    return image


def despill_green(image: Image.Image) -> Image.Image:
    pixels = image.load()
    for y in range(image.height):
        for x in range(image.width):
            red, green, blue, alpha = pixels[x, y]
            if alpha and green > max(red, blue) + 18:
                pixels[x, y] = (red, max(red, blue), blue, alpha)
    return image


def normalize_sheet(source: Path, out: Path, target_height: int) -> None:
    image = Image.open(source).convert("RGBA")
    columns = 6
    rows = 7
    frame_size = 256
    cell_width = image.width / columns
    cell_height = image.height / rows
    sheet = Image.new("RGBA", (columns * frame_size, rows * frame_size), (0, 0, 0, 0))
    for row in range(rows):
        for column in range(FRAMES_BY_ROW[row]):
            left = round(column * cell_width + 2)
            top = round(row * cell_height + 2)
            right = round((column + 1) * cell_width - 2)
            bottom = round((row + 1) * cell_height - 2)
            cell = remove_background_and_noise(image.crop((left, top, right, bottom)))
            bbox = cell.getchannel("A").getbbox()
            if not bbox:
                continue
            sprite = cell.crop(bbox)
            scaled_height = min(target_height, sprite.height * 2)
            scale = scaled_height / sprite.height
            scaled_width = max(1, round(sprite.width * scale))
            scaled_height = max(1, round(sprite.height * scale))
            sprite = sprite.resize((scaled_width, scaled_height), Image.Resampling.NEAREST)
            x = column * frame_size + (frame_size - scaled_width) // 2
            y = row * frame_size + 220 - scaled_height
            if y < row * frame_size + 24:
                y = row * frame_size + 24
            sheet.alpha_composite(sprite, (x, y))
    out.parent.mkdir(parents=True, exist_ok=True)
    despill_green(sheet).save(out)
    print(out)


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--source", required=True)
    parser.add_argument("--out", required=True)
    parser.add_argument("--target-height", type=int, default=188)
    args = parser.parse_args()
    normalize_sheet(Path(args.source), Path(args.out), args.target_height)
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
