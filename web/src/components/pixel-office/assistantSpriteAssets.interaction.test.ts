// @ts-nocheck
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { inflateSync } from 'node:zlib';

type Rgba = [number, number, number, number];

function readPngRgba(path: string): { width: number; height: number; rows: Rgba[][] } {
  const data = readFileSync(path);
  if (data.subarray(0, 8).toString('hex') !== '89504e470d0a1a0a') {
    throw new Error(`${path} 不是 PNG 文件`);
  }

  let offset = 8;
  let width = 0;
  let height = 0;
  let colorType = 0;
  const idat: Buffer[] = [];

  while (offset < data.length) {
    const length = data.readUInt32BE(offset);
    const type = data.subarray(offset + 4, offset + 8).toString('ascii');
    const chunk = data.subarray(offset + 8, offset + 8 + length);
    offset += length + 12;

    if (type === 'IHDR') {
      width = chunk.readUInt32BE(0);
      height = chunk.readUInt32BE(4);
      const bitDepth = chunk.readUInt8(8);
      colorType = chunk.readUInt8(9);
      const interlace = chunk.readUInt8(12);
      if (bitDepth !== 8 || interlace !== 0 || colorType !== 6) {
        throw new Error(`${path} 必须是 8-bit RGBA 非隔行 PNG`);
      }
    } else if (type === 'IDAT') {
      idat.push(chunk);
    } else if (type === 'IEND') {
      break;
    }
  }

  const bytesPerPixel = 4;
  const scanlines = inflateSync(Buffer.concat(idat));
  const rows: Rgba[][] = [];
  let scanOffset = 0;
  let previous = new Uint8Array(width * bytesPerPixel);

  for (let y = 0; y < height; y += 1) {
    const filter = scanlines.readUInt8(scanOffset);
    scanOffset += 1;
    const row = Uint8Array.from(scanlines.subarray(scanOffset, scanOffset + width * bytesPerPixel));
    scanOffset += width * bytesPerPixel;

    for (let index = 0; index < row.length; index += 1) {
      const left = index >= bytesPerPixel ? row[index - bytesPerPixel] : 0;
      const up = previous[index] ?? 0;
      const upperLeft = index >= bytesPerPixel ? previous[index - bytesPerPixel] ?? 0 : 0;
      if (filter === 1) row[index] = (row[index] + left) & 255;
      else if (filter === 2) row[index] = (row[index] + up) & 255;
      else if (filter === 3) row[index] = (row[index] + Math.floor((left + up) / 2)) & 255;
      else if (filter === 4) {
        const candidate = left + up - upperLeft;
        const leftDistance = Math.abs(candidate - left);
        const upDistance = Math.abs(candidate - up);
        const upperLeftDistance = Math.abs(candidate - upperLeft);
        const predictor = leftDistance <= upDistance && leftDistance <= upperLeftDistance
          ? left
          : upDistance <= upperLeftDistance
            ? up
            : upperLeft;
        row[index] = (row[index] + predictor) & 255;
      } else if (filter !== 0) {
        throw new Error(`${path} 使用了不支持的 PNG filter ${filter}`);
      }
    }

    rows.push(Array.from({ length: width }, (_, x) => {
      const start = x * bytesPerPixel;
      return [row[start], row[start + 1], row[start + 2], row[start + 3]] as Rgba;
    }));
    previous = row;
  }

  return { width, height, rows };
}

function countBottomShoePixels(path: string) {
  const image = readPngRgba(path);
  let count = 0;
  for (let y = 225; y < 238; y += 1) {
    for (let x = 100; x < 156; x += 1) {
      const [red, green, blue, alpha] = image.rows[y]?.[x] ?? [0, 0, 0, 0];
      if (alpha > 40 && red + green + blue < 115) count += 1;
    }
  }
  return count;
}

const assistant02FrontActions = ['idle', 'walk-s', 'working', 'drowsy', 'scolded'] as const;

for (const action of assistant02FrontActions) {
  const frameDir = join('public/assets/office-sprites/characters/assistant-02', action);
  const frameCount = action === 'walk-s' ? 6 : 4;
  for (let index = 1; index <= frameCount; index += 1) {
    const frame = `${String(index).padStart(2, '0')}`;
    const path = join(frameDir, `character-assistant-02-${action}-${frame}.png`);
    const shoePixels = countBottomShoePixels(path);
    if (shoePixels < 24) {
      throw new Error(`${path} 底部鞋子像素不足，正面 Q 版角色不能缺腿脚: ${shoePixels}`);
    }
  }
}
