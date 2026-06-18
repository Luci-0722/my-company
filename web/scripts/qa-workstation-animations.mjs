import { inflateSync } from 'node:zlib';
import { existsSync, readFileSync, readdirSync } from 'node:fs';
import { join } from 'node:path';

function argValue(name) {
  const index = process.argv.indexOf(name);
  if (index < 0) return '';
  return process.argv[index + 1] || '';
}

const assetDir = argValue('--dir') || new URL('../public/assets/office-sprites/', import.meta.url).pathname;
const aliasManifestPath = new URL('../src/utils/officeSpritePathAliases.generated.json', import.meta.url).pathname;
const spriteAssetPrefix = '/assets/office-sprites/';
const assetAliases = existsSync(aliasManifestPath)
  ? JSON.parse(readFileSync(aliasManifestPath, 'utf8'))
  : {};
const enforce = process.argv.includes('--enforce');
const requireComplete = process.argv.includes('--require-complete');
const auditChairBacks = process.argv.includes('--audit-chair-backs') || process.argv.includes('--enforce-chair-backs');
const enforceChairBacks = process.argv.includes('--enforce-chair-backs');
const deskStartY = Number.parseInt(process.env.WORKSTATION_DESK_START_Y || '240', 10);
const stableDeskStartY = Number.parseInt(process.env.WORKSTATION_STABLE_DESK_START_Y || '220', 10);
const marginMin = Number.parseInt(process.env.WORKSTATION_MARGIN_MIN || '30', 10);
const maxFootprintDrift = Number.parseInt(process.env.WORKSTATION_MAX_FOOTPRINT_DRIFT || '6', 10);
const maxVisualSizeDrift = Number.parseInt(process.env.WORKSTATION_MAX_VISUAL_SIZE_DRIFT || '10', 10);
const maxDeskChangedPixels = Number.parseInt(process.env.WORKSTATION_MAX_DESK_CHANGED_PIXELS || '480', 10);
const maxLayeredDeskChangedPixels = Number.parseInt(process.env.WORKSTATION_MAX_LAYERED_DESK_CHANGED_PIXELS || '32', 10);
const maxDeskLikePixels = Number.parseInt(process.env.WORKSTATION_MAX_DESK_LIKE_PIXELS || '1800', 10);
const maxChairBackLikePixels = Number.parseInt(process.env.WORKSTATION_MAX_CHAIR_BACK_LIKE_PIXELS || '1800', 10);
const deskFrontOpaqueAlpha = Number.parseInt(process.env.WORKSTATION_DESK_FRONT_OPAQUE_ALPHA || '220', 10);
const minLaptopRimCoverage = Number.parseFloat(process.env.WORKSTATION_MIN_LAPTOP_RIM_COVERAGE || '0.995');
const minLaptopRimRows = Number.parseInt(process.env.WORKSTATION_MIN_LAPTOP_RIM_ROWS || '3', 10);
const minLaptopRimRunWidth = Number.parseInt(process.env.WORKSTATION_MIN_LAPTOP_RIM_RUN_WIDTH || '95', 10);
const styles = Array.from({ length: 8 }, (_, index) => `style-${String(index + 1).padStart(2, '0')}`);
const staticPersonStates = ['idle', 'working', 'thinking', 'sleeping', 'loafing'];
const animatedPersonStates = ['working', 'loafing', 'coffee', 'daze', 'sleeping', 'tidying'];

function parsePng(path) {
  const data = readFileSync(path);
  const signature = data.subarray(0, 8).toString('hex');
  if (signature !== '89504e470d0a1a0a') {
    throw new Error(`${path} 不是 PNG 文件`);
  }

  let offset = 8;
  let width = 0;
  let height = 0;
  let bitDepth = 0;
  let colorType = 0;
  const idat = [];

  while (offset < data.length) {
    const length = data.readUInt32BE(offset);
    const type = data.subarray(offset + 4, offset + 8).toString('ascii');
    const chunk = data.subarray(offset + 8, offset + 8 + length);
    offset += 12 + length;
    if (type === 'IHDR') {
      width = chunk.readUInt32BE(0);
      height = chunk.readUInt32BE(4);
      bitDepth = chunk[8];
      colorType = chunk[9];
    } else if (type === 'IDAT') {
      idat.push(chunk);
    } else if (type === 'IEND') {
      break;
    }
  }

  if (bitDepth !== 8 || ![2, 6].includes(colorType)) {
    throw new Error(`${path} 使用了未支持的 PNG 格式 bitDepth=${bitDepth} colorType=${colorType}`);
  }

  const channels = colorType === 6 ? 4 : 3;
  const bytesPerPixel = channels;
  const stride = width * channels;
  const raw = inflateSync(Buffer.concat(idat));
  const pixels = new Uint8Array(width * height * 4);
  let rawOffset = 0;
  let previous = new Uint8Array(stride);

  for (let y = 0; y < height; y += 1) {
    const filter = raw[rawOffset];
    rawOffset += 1;
    const scanline = new Uint8Array(raw.subarray(rawOffset, rawOffset + stride));
    rawOffset += stride;
    const recon = new Uint8Array(stride);

    for (let x = 0; x < stride; x += 1) {
      const left = x >= bytesPerPixel ? recon[x - bytesPerPixel] : 0;
      const up = previous[x] || 0;
      const upLeft = x >= bytesPerPixel ? previous[x - bytesPerPixel] || 0 : 0;
      let predict = 0;
      if (filter === 1) {
        predict = left;
      } else if (filter === 2) {
        predict = up;
      } else if (filter === 3) {
        predict = Math.floor((left + up) / 2);
      } else if (filter === 4) {
        const p = left + up - upLeft;
        const pa = Math.abs(p - left);
        const pb = Math.abs(p - up);
        const pc = Math.abs(p - upLeft);
        predict = pa <= pb && pa <= pc ? left : (pb <= pc ? up : upLeft);
      } else if (filter !== 0) {
        throw new Error(`${path} 使用了未支持的 PNG filter=${filter}`);
      }
      recon[x] = (scanline[x] + predict) & 255;
    }

    for (let x = 0; x < width; x += 1) {
      const src = x * channels;
      const dst = (y * width + x) * 4;
      pixels[dst] = recon[src];
      pixels[dst + 1] = recon[src + 1];
      pixels[dst + 2] = recon[src + 2];
      pixels[dst + 3] = channels === 4 ? recon[src + 3] : 255;
    }
    previous = recon;
  }

  return { width, height, pixels };
}

function alphaBBox(image, startY = 0) {
  let left = image.width;
  let top = image.height;
  let right = -1;
  let bottom = -1;
  for (let y = startY; y < image.height; y += 1) {
    for (let x = 0; x < image.width; x += 1) {
      const alpha = image.pixels[(y * image.width + x) * 4 + 3];
      if (alpha === 0) continue;
      left = Math.min(left, x);
      top = Math.min(top, y);
      right = Math.max(right, x + 1);
      bottom = Math.max(bottom, y + 1);
    }
  }
  if (right < 0) return null;
  return { left, top, right, bottom, width: right - left, height: bottom - top };
}

function bboxDrift(a, b) {
  if (!a || !b) return Number.POSITIVE_INFINITY;
  return Math.max(
    Math.abs(a.left - b.left),
    Math.abs(a.top - b.top),
    Math.abs(a.right - b.right),
    Math.abs(a.bottom - b.bottom),
  );
}

function margin(image, bbox) {
  if (!bbox) return 0;
  return Math.min(bbox.left, bbox.top, image.width - bbox.right, image.height - bbox.bottom);
}

function changedPixels(a, b, startY) {
  if (a.width !== b.width || a.height !== b.height) return Number.POSITIVE_INFINITY;
  let changed = 0;
  for (let y = startY; y < a.height; y += 1) {
    for (let x = 0; x < a.width; x += 1) {
      const offset = (y * a.width + x) * 4;
      const delta = Math.abs(a.pixels[offset] - b.pixels[offset])
        + Math.abs(a.pixels[offset + 1] - b.pixels[offset + 1])
        + Math.abs(a.pixels[offset + 2] - b.pixels[offset + 2])
        + Math.abs(a.pixels[offset + 3] - b.pixels[offset + 3]);
      if (delta > 40) changed += 1;
    }
  }
  return changed;
}

function alphaComposite(back, front) {
  if (back.width !== front.width || back.height !== front.height) return null;
  const pixels = new Uint8Array(back.pixels.length);
  for (let offset = 0; offset < back.pixels.length; offset += 4) {
    const frontAlpha = front.pixels[offset + 3] / 255;
    const backAlpha = back.pixels[offset + 3] / 255;
    const outAlpha = frontAlpha + backAlpha * (1 - frontAlpha);
    if (outAlpha <= 0) {
      pixels[offset] = 0;
      pixels[offset + 1] = 0;
      pixels[offset + 2] = 0;
      pixels[offset + 3] = 0;
      continue;
    }
    for (let channel = 0; channel < 3; channel += 1) {
      const frontValue = front.pixels[offset + channel] * frontAlpha;
      const backValue = back.pixels[offset + channel] * backAlpha * (1 - frontAlpha);
      pixels[offset + channel] = Math.round((frontValue + backValue) / outAlpha);
    }
    pixels[offset + 3] = Math.round(outAlpha * 255);
  }
  return { width: back.width, height: back.height, pixels };
}

function layeredDeskChangedPixels(base, image, deskFront) {
  const baseComposited = alphaComposite(base, deskFront);
  const imageComposited = alphaComposite(image, deskFront);
  if (!baseComposited || !imageComposited) return Number.POSITIVE_INFINITY;
  let changed = 0;
  for (let y = 0; y < base.height; y += 1) {
    for (let x = 0; x < base.width; x += 1) {
      const offset = (y * base.width + x) * 4;
      if (deskFront.pixels[offset + 3] < deskFrontOpaqueAlpha) continue;
      const delta = Math.abs(baseComposited.pixels[offset] - imageComposited.pixels[offset])
        + Math.abs(baseComposited.pixels[offset + 1] - imageComposited.pixels[offset + 1])
        + Math.abs(baseComposited.pixels[offset + 2] - imageComposited.pixels[offset + 2])
        + Math.abs(baseComposited.pixels[offset + 3] - imageComposited.pixels[offset + 3]);
      if (delta > 8) changed += 1;
    }
  }
  return changed;
}

function deskLikePixels(image, deskFront) {
  if (!deskFront || image.width !== deskFront.width || image.height !== deskFront.height) return Number.POSITIVE_INFINITY;
  let similar = 0;
  for (let y = 0; y < image.height; y += 1) {
    for (let x = 0; x < image.width; x += 1) {
      const offset = (y * image.width + x) * 4;
      const imageAlpha = image.pixels[offset + 3];
      const deskAlpha = deskFront.pixels[offset + 3];
      if (imageAlpha < 160 || deskAlpha < deskFrontOpaqueAlpha) continue;
      const delta = Math.abs(image.pixels[offset] - deskFront.pixels[offset])
        + Math.abs(image.pixels[offset + 1] - deskFront.pixels[offset + 1])
        + Math.abs(image.pixels[offset + 2] - deskFront.pixels[offset + 2]);
      if (delta < 18) similar += 1;
    }
  }
  return similar;
}

function samePixels(a, b) {
  if (!a || !b || a.width !== b.width || a.height !== b.height || a.pixels.length !== b.pixels.length) return false;
  for (let index = 0; index < a.pixels.length; index += 1) {
    if (a.pixels[index] !== b.pixels[index]) return false;
  }
  return true;
}

function listPngFiles(dir, prefix = '') {
  return readdirSync(dir, { withFileTypes: true }).flatMap((entry) => {
    const relativePath = prefix ? `${prefix}/${entry.name}` : entry.name;
    const fullPath = join(dir, entry.name);
    if (entry.isDirectory()) return listPngFiles(fullPath, relativePath);
    return entry.isFile() && entry.name.endsWith('.png') ? [relativePath] : [];
  });
}

function workstationPersonFile(style, state, frame = '') {
  const suffix = frame ? `-${frame}` : '';
  return `workstations/${style}/person/${state}/workstation-person-${style}-${state}${suffix}.png`;
}

function workstationDeskFrontFile(style) {
  return `workstations/${style}/desk/workstation-${style}-desk-front.png`;
}

function toAssetPath(file) {
  return `${spriteAssetPrefix}${file}`;
}

function fromAssetPath(assetPath) {
  return assetPath.startsWith(spriteAssetPrefix) ? assetPath.slice(spriteAssetPrefix.length) : assetPath;
}

function resolveAssetPath(assetPath) {
  let current = assetPath;
  for (let index = 0; index < 8; index += 1) {
    const next = assetAliases[current];
    if (!next || next === current) return current;
    current = next;
  }
  return current;
}

function resolveFile(file) {
  return fromAssetPath(resolveAssetPath(toAssetPath(file)));
}

function logicalFileExists(file) {
  return existsSync(join(assetDir, resolveFile(file)));
}

function isChairBackLikePixel(image, x, y) {
  const offset = (y * image.width + x) * 4;
  const red = image.pixels[offset];
  const green = image.pixels[offset + 1];
  const blue = image.pixels[offset + 2];
  const alpha = image.pixels[offset + 3];
  const maxChannel = Math.max(red, green, blue);
  const minChannel = Math.min(red, green, blue);
  return alpha > 160 && maxChannel < 112 && maxChannel - minChannel < 58;
}

function chairBackLikePixels(image) {
  const sideBands = [
    [Math.round(image.width * 0.32), Math.round(image.width * 0.45)],
    [Math.round(image.width * 0.55), Math.round(image.width * 0.68)],
  ];
  const top = Math.round(image.height * 0.29);
  const bottom = Math.round(image.height * 0.61);
  let left = 0;
  let right = 0;

  sideBands.forEach(([startX, endX], bandIndex) => {
    for (let y = top; y < bottom; y += 1) {
      for (let x = startX; x < endX; x += 1) {
        if (!isChairBackLikePixel(image, x, y)) continue;
        if (bandIndex === 0) left += 1;
        else right += 1;
      }
    }
  });

  return { left, right, total: left + right };
}

function longestRun(values) {
  if (!values.length) return null;
  let start = values[0];
  let previous = values[0];
  let best = { start, end: previous, length: 1 };
  for (let index = 1; index < values.length; index += 1) {
    const value = values[index];
    if (value === previous + 1) {
      previous = value;
      continue;
    }
    const length = previous - start + 1;
    if (length > best.length) best = { start, end: previous, length };
    start = value;
    previous = value;
  }
  const length = previous - start + 1;
  if (length > best.length) best = { start, end: previous, length };
  return best;
}

function isLaptopBodyPixel(image, x, y) {
  const offset = (y * image.width + x) * 4;
  const red = image.pixels[offset];
  const green = image.pixels[offset + 1];
  const blue = image.pixels[offset + 2];
  const alpha = image.pixels[offset + 3];
  const maxChannel = Math.max(red, green, blue);
  const minChannel = Math.min(red, green, blue);
  return alpha > 180
    && red >= 90 && red <= 225
    && green >= 85 && green <= 225
    && blue >= 80 && blue <= 220
    && maxChannel - minChannel <= 45
    && Math.abs(red - green) <= 35
    && Math.abs(green - blue) <= 40;
}

function isDarkRimPixel(image, x, y) {
  if (y < 0 || y >= image.height) return false;
  const offset = (y * image.width + x) * 4;
  return image.pixels[offset + 3] > 180
    && image.pixels[offset] < 90
    && image.pixels[offset + 1] < 90
    && image.pixels[offset + 2] < 90;
}

function laptopTopRimCoverage(image) {
  const candidates = [];
  for (let y = 245; y < 315; y += 1) {
    const pixels = [];
    for (let x = 110; x < 390; x += 1) {
      if (isDarkRimPixel(image, x, y)) pixels.push(x);
    }
    const run = longestRun(pixels);
    if (run && run.length >= minLaptopRimRunWidth) candidates.push({ y, run });
  }
  if (!candidates.length) return null;

  const best = candidates.reduce((winner, item) => (item.run.length > winner.run.length ? item : winner), candidates[0]);
  const { y, run } = best;
  const covered = new Set(candidates
    .filter((item) => item.run.length >= minLaptopRimRunWidth)
    .map((item) => item.y));
  let coveredRows = 0;
  for (let rimY = y - 2; rimY <= y + 2; rimY += 1) {
    if (covered.has(rimY)) coveredRows += 1;
  }
  return { coverage: Math.min(1, run.length / minLaptopRimRunWidth), rows: coveredRows, width: run.length, y };
}

function groupFrames(files) {
  const groups = new Map();
  files.forEach((file) => {
    const name = file.split('/').pop() || file;
    const match = name.match(/^workstation-person-(style-\d+)-(working|loafing|coffee|daze|sleeping|tidying)-(\d+)\.png$/);
    if (!match) return;
    const [, style, state, frame] = match;
    const key = `${style}:${state}`;
    if (!groups.has(key)) groups.set(key, []);
    groups.get(key).push({ file, frame: Number.parseInt(frame, 10) });
  });
  return [...groups.entries()].map(([key, value]) => [key, value.sort((a, b) => a.frame - b.frame)]);
}

function groupStaticFrames(files) {
  const groups = new Map();
  files.forEach((file) => {
    const name = file.split('/').pop() || file;
    const match = name.match(/^workstation-person-(style-\d+)-(idle|working|thinking|sleeping|loafing)\.png$/);
    if (!match) return;
    const [, style, state] = match;
    groups.set(`${style}:${state}`, [{ file, frame: 1 }]);
  });
  return [...groups.entries()];
}

const physicalFiles = listPngFiles(assetDir);
const aliasFiles = Object.keys(assetAliases)
  .filter((assetPath) => assetPath.startsWith(`${spriteAssetPrefix}workstations/`))
  .map(fromAssetPath);
const files = [...new Set([...physicalFiles, ...aliasFiles])].sort();
const missingRequired = [];
styles.forEach((style) => {
  staticPersonStates.forEach((state) => {
    const file = workstationPersonFile(style, state);
    if (!logicalFileExists(file)) missingRequired.push(file);
  });
  animatedPersonStates.forEach((state) => {
    for (let frame = 1; frame <= 4; frame += 1) {
      const file = workstationPersonFile(style, state, String(frame).padStart(2, '0'));
      if (!logicalFileExists(file)) missingRequired.push(file);
    }
  });
});
const groups = groupFrames(files);
const staticGroups = groupStaticFrames(files);
const failures = [];

if (requireComplete && missingRequired.length) {
  failures.push(`缺少独立人物层资产 ${missingRequired.length} 个: ${missingRequired.slice(0, 12).join(', ')}${missingRequired.length > 12 ? ' ...' : ''}`);
}

if (requireComplete) {
  styles.forEach((style) => {
    for (let frame = 1; frame <= 4; frame += 1) {
      const frameText = String(frame).padStart(2, '0');
      const dazeFile = workstationPersonFile(style, 'daze', frameText);
      const tidyingFile = workstationPersonFile(style, 'tidying', frameText);
      if (!logicalFileExists(dazeFile) || !logicalFileExists(tidyingFile)) continue;
      if (samePixels(parsePng(join(assetDir, resolveFile(dazeFile))), parsePng(join(assetDir, resolveFile(tidyingFile))))) {
        failures.push(`${style}:tidying-${frameText}: tidying 帧不能复用 daze-${frameText}`);
      }
    }
  });
}

function validateGroup(key, frameFiles, expectedFrameCount) {
  const [style] = key.split(':');
  const frames = frameFiles.map(({ file }) => ({ file, image: parsePng(join(assetDir, resolveFile(file))) }));
  const deskFrontPath = join(assetDir, workstationDeskFrontFile(style));
  const deskFront = existsSync(deskFrontPath) ? parsePng(deskFrontPath) : null;
  const sizes = new Set(frames.map(({ image }) => `${image.width}x${image.height}`));
  const bboxes = frames.map(({ image }) => alphaBBox(image));
  const footprints = frames.map(({ image }) => alphaBBox(image, deskStartY));
  const deskFrontBBox = deskFront ? alphaBBox(deskFront) : null;
  const baseBBox = bboxes[0];
  const baseFootprint = footprints[0];
  const baseImage = frames[0]?.image;
  const minMargin = Math.min(...frames.map(({ image }, index) => margin(image, bboxes[index])));
  const visualSizeDrift = Math.max(...bboxes.map((bbox) => (
    !bbox || !baseBBox
      ? Number.POSITIVE_INFINITY
      : Math.max(Math.abs(bbox.width - baseBBox.width), Math.abs(bbox.height - baseBBox.height))
  )));
  const footprintDrift = Math.max(...footprints.map((bbox) => bboxDrift(baseFootprint, bbox)));
  const deskChangedPixels = deskFront
    ? 0
    : Math.max(...frames.map(({ image }) => (
      baseImage ? changedPixels(baseImage, image, stableDeskStartY) : Number.POSITIVE_INFINITY
    )));
  const layeredDeskPixels = deskFront
    ? Math.max(...frames.map(({ image }) => (
      baseImage ? layeredDeskChangedPixels(baseImage, image, deskFront) : Number.POSITIVE_INFINITY
    )))
    : Number.POSITIVE_INFINITY;
  const deskLikePixelCount = deskFront
    ? Math.max(...frames.map(({ image }) => deskLikePixels(image, deskFront)))
    : Number.POSITIVE_INFINITY;
  const chairBackPixelCounts = auditChairBacks
    ? frames.map(({ image }) => chairBackLikePixels(image))
    : [];
  const maxChairBackPixels = chairBackPixelCounts.length
    ? Math.max(...chairBackPixelCounts.map((count) => count.total))
    : 0;
  const deskFrontMargin = deskFront && deskFrontBBox ? margin(deskFront, deskFrontBBox) : 0;
  const problems = [];

  if (frames.length !== expectedFrameCount) problems.push(`帧数=${frames.length}`);
  if (sizes.size !== 1) problems.push(`画布尺寸不一致=${[...sizes].join(',')}`);
  if (minMargin < marginMin) problems.push(`透明安全边距 ${minMargin}px < ${marginMin}px`);
  if (deskFront) {
    if (!deskFrontBBox) problems.push('桌子前景层为空');
    if (deskFrontMargin < marginMin) problems.push(`桌子前景层透明安全边距 ${deskFrontMargin}px < ${marginMin}px`);
    const laptopRim = laptopTopRimCoverage(deskFront);
    if (!laptopRim) {
      problems.push('桌子前景层笔记本顶边无法定位');
    } else if (laptopRim.coverage < minLaptopRimCoverage) {
      problems.push(`桌子前景层笔记本顶边不连续 ${(laptopRim.coverage * 100).toFixed(1)}% < ${(minLaptopRimCoverage * 100).toFixed(1)}%`);
    } else if (laptopRim.rows < minLaptopRimRows) {
      problems.push(`桌子前景层笔记本顶边厚度 ${laptopRim.rows}px < ${minLaptopRimRows}px`);
    }
    if (layeredDeskPixels > maxLayeredDeskChangedPixels) {
      problems.push(`分层合成后桌子变化像素 ${layeredDeskPixels}px > ${maxLayeredDeskChangedPixels}px`);
    }
    if (deskLikePixelCount > maxDeskLikePixels) {
      problems.push(`人物层疑似包含桌子像素 ${deskLikePixelCount}px > ${maxDeskLikePixels}px`);
    }
  }
  if (enforceChairBacks && maxChairBackPixels > maxChairBackLikePixels) {
    problems.push(`人物层疑似包含椅背/靠背像素 ${maxChairBackPixels}px > ${maxChairBackLikePixels}px`);
  }
  if (visualSizeDrift > maxVisualSizeDrift) problems.push(`主体尺寸漂移 ${visualSizeDrift}px > ${maxVisualSizeDrift}px`);
  if (footprintDrift > maxFootprintDrift) problems.push(`桌体/下半区边界漂移 ${footprintDrift}px > ${maxFootprintDrift}px`);
  if (!deskFront && deskChangedPixels > maxDeskChangedPixels) problems.push(`固定桌子带变化像素 ${deskChangedPixels}px > ${maxDeskChangedPixels}px`);

  const status = problems.length ? 'FAIL' : 'OK';
  console.log([
    status.padEnd(4),
    key.padEnd(18),
    `frames=${frames.length}`,
    `size=${[...sizes].join(',')}`,
    `margin=${minMargin}px`,
    `visualDrift=${visualSizeDrift}px`,
    `deskFootprintDrift=${footprintDrift}px`,
    deskFront ? `deskLayer=front:${deskFrontMargin}px,composite=${layeredDeskPixels}px,deskLike=${deskLikePixelCount}px` : `deskPixels=${deskChangedPixels}px`,
    auditChairBacks ? `chairBackLike=${maxChairBackPixels}px` : '',
  ].filter(Boolean).join('  '));

  if (problems.length) {
    failures.push(`${key}: ${problems.join('；')}`);
  }
}

staticGroups.forEach(([key, frameFiles]) => validateGroup(key, frameFiles, 1));
groups.forEach(([key, frameFiles]) => validateGroup(key, frameFiles, 4));

console.log(`\n检查 ${groups.length} 组工位动画。`);
if (failures.length) {
  console.log(`发现 ${failures.length} 组需要治理：`);
  failures.forEach((item) => console.log(`- ${item}`));
}

if ((enforce || enforceChairBacks) && failures.length) {
  process.exitCode = 1;
}
