// 我的世界 - 方块放置与破坏核心逻辑。
// 职责：维护方块数据（BlockGrid）、射线拾取（pickBlock）、破坏/放置控制器（BlockInteraction）。
// 纯逻辑部分不依赖具体渲染实现，Raycaster 相关依赖 Three.js，便于渲染模块直接复用。

import * as THREE from 'three';

/** 方块在体素网格中的坐标。 */
export type BlockPos = {
  x: number;
  y: number;
  z: number;
};

/** 坐标 → 唯一 key，用于 Set/Map 存储。 */
export function blockKey(x: number, y: number, z: number): string {
  return `${x},${y},${z}`;
}

/** 从 key 解析坐标。 */
export function blockPosFromKey(key: string): BlockPos {
  const parts = key.split(',').map(Number);
  return { x: parts[0] || 0, y: parts[1] || 0, z: parts[2] || 0 };
}

/** 射线拾取结果：命中的方块 + 命中面法线方向（用于放置方块）。 */
export type BlockPick = {
  /** 被命中的方块坐标。 */
  block: BlockPos;
  /** 命中面的法线（整数方向），沿该方向相邻格可放置方块。 */
  normal: { x: number; y: number; z: number };
};

/**
 * BlockGrid 维护体素世界的方块集合。
 * 以 key 为唯一标识，支持添加/移除/查询；与场景 Mesh 同步由渲染层负责。
 */
export class BlockGrid {
  private blocks: Set<string>;

  constructor(initial?: Iterable<BlockPos>) {
    this.blocks = new Set();
    if (initial) {
      for (const pos of initial) {
        this.add(pos.x, pos.y, pos.z);
      }
    }
  }

  /** 是否存在该坐标的方块。 */
  has(x: number, y: number, z: number): boolean {
    return this.blocks.has(blockKey(x, y, z));
  }

  /** 添加方块，返回是否新增（false 表示已存在）。 */
  add(x: number, y: number, z: number): boolean {
    const key = blockKey(x, y, z);
    if (this.blocks.has(key)) {
      return false;
    }
    this.blocks.add(key);
    return true;
  }

  /** 移除方块，返回是否成功删除（false 表示不存在）。 */
  remove(x: number, y: number, z: number): boolean {
    return this.blocks.delete(blockKey(x, y, z));
  }

  /** 当前方块数量。 */
  get size(): number {
    return this.blocks.size;
  }

  /** 遍历全部方块坐标。 */
  forEach(callback: (pos: BlockPos) => void): void {
    for (const key of this.blocks) {
      callback(blockPosFromKey(key));
    }
  }

  /** 清空所有方块。 */
  clear(): void {
    this.blocks.clear();
  }
}

/**
 * pickBlock 使用 Raycaster 检测鼠标命中的方块。
 * @param raycaster 已从相机出发的射线
 * @param grid 方块数据
 * @param blockSize 单个方块边长（默认 1）
 * @returns 命中信息；未命中返回 null
 */
export function pickBlock(raycaster: THREE.Raycaster, grid: BlockGrid, blockSize = 1): BlockPick | null {
  // 世界坐标转体素坐标：方块中心位于 (x+0.5)*size, (y+0.5)*size, (z+0.5)*size
  // 射线与体素网格求交：遍历射线经过的体素格子（DDA 算法）
  const origin = raycaster.ray.origin.clone();
  const dir = raycaster.ray.direction.clone();

  // 将射线变换到体素坐标空间（size=1）
  const inv = 1 / blockSize;
  const o = { x: origin.x * inv, y: origin.y * inv, z: origin.z * inv };
  const d = { x: dir.x, y: dir.y, z: dir.z };

  // DDA：从射线起点所在格子开始，沿射线方向逐格前进
  let x = Math.floor(o.x);
  let y = Math.floor(o.y);
  let z = Math.floor(o.z);

  const stepX = d.x > 0 ? 1 : d.x < 0 ? -1 : 0;
  const stepY = d.y > 0 ? 1 : d.y < 0 ? -1 : 0;
  const stepZ = d.z > 0 ? 1 : d.z < 0 ? -1 : 0;

  const tDeltaX = d.x !== 0 ? Math.abs(1 / d.x) : Infinity;
  const tDeltaY = d.y !== 0 ? Math.abs(1 / d.y) : Infinity;
  const tDeltaZ = d.z !== 0 ? Math.abs(1 / d.z) : Infinity;

  let tMaxX = d.x !== 0 ? ((stepX > 0 ? x + 1 - o.x : o.x - x) * tDeltaX) : Infinity;
  let tMaxY = d.y !== 0 ? ((stepY > 0 ? y + 1 - o.y : o.y - y) * tDeltaY) : Infinity;
  let tMaxZ = d.z !== 0 ? ((stepZ > 0 ? z + 1 - o.z : o.z - z) * tDeltaZ) : Infinity;

  // 记录上一次跨过的面法线
  let lastNormal = { x: 0, y: 0, z: 0 };

  const maxSteps = 512;
  for (let i = 0; i < maxSteps; i++) {
    if (grid.has(x, y, z)) {
      return {
        block: { x, y, z },
        normal: lastNormal,
      };
    }
    if (tMaxX < tMaxY && tMaxX < tMaxZ) {
      x += stepX;
      tMaxX += tDeltaX;
      lastNormal = { x: -stepX, y: 0, z: 0 };
    } else if (tMaxY < tMaxZ) {
      y += stepY;
      tMaxY += tDeltaY;
      lastNormal = { x: 0, y: -stepY, z: 0 };
    } else {
      z += stepZ;
      tMaxZ += tDeltaZ;
      lastNormal = { x: 0, y: 0, z: -stepZ };
    }
  }
  return null;
}

/** 计算放置方块的相邻坐标。 */
export function adjacentPos(block: BlockPos, normal: { x: number; y: number; z: number }): BlockPos {
  return {
    x: block.x + normal.x,
    y: block.y + normal.y,
    z: block.z + normal.z,
  };
}

/**
 * BlockInteraction 绑定 DOM 容器，实现鼠标拾取/破坏/放置交互。
 * 渲染层只需提供 scene（用于创建高亮框）、camera 和 raycaster 更新回调。
 */
export class BlockInteraction {
  private grid: BlockGrid;
  private raycaster: THREE.Raycaster;
  private highlight: THREE.Mesh | null = null;
  private scene: THREE.Scene;
  private camera: THREE.Camera;
  private blockSize: number;
  private hoveredKey: string | null = null;

  /** 左键破坏回调（参数为被破坏的坐标）。 */
  onBreak?: (pos: BlockPos) => void;
  /** 右键放置回调（参数为放置的坐标）。 */
  onPlace?: (pos: BlockPos) => void;

  constructor(scene: THREE.Scene, camera: THREE.Camera, grid: BlockGrid, blockSize = 1) {
    this.scene = scene;
    this.camera = camera;
    this.grid = grid;
    this.blockSize = blockSize;
    this.raycaster = new THREE.Raycaster();
  }

  /** 根据屏幕坐标更新拾取高亮（渲染循环中调用）。 */
  updateFromScreen(clientX: number, clientY: number, canvas: HTMLCanvasElement): BlockPick | null {
    const rect = canvas.getBoundingClientRect();
    const nx = ((clientX - rect.left) / rect.width) * 2 - 1;
    const ny = -((clientY - rect.top) / rect.height) * 2 + 1;
    this.raycaster.setFromCamera(new THREE.Vector2(nx, ny), this.camera);
    const pick = pickBlock(this.raycaster, this.grid, this.blockSize);
    this.updateHighlight(pick);
    return pick;
  }

  /** 处理左键：破坏当前悬停的方块。 */
  breakHovered(): BlockPos | null {
    if (this.hoveredKey === null) {
      return null;
    }
    const pos = blockPosFromKey(this.hoveredKey);
    if (!this.grid.remove(pos.x, pos.y, pos.z)) {
      return null;
    }
    this.hoveredKey = null;
    this.clearHighlight();
    this.onBreak?.(pos);
    return pos;
  }

  /** 处理右键：在悬停方块的相邻位置放置新方块。 */
  placeHovered(): BlockPos | null {
    if (this.hoveredKey === null) {
      return null;
    }
    // 重新拾取获取法线；使用当前悬停 key 反查不到法线，需要保留最近一次 pick
    if (!this.lastPick) {
      return null;
    }
    const target = adjacentPos(this.lastPick.block, this.lastPick.normal);
    if (this.grid.has(target.x, target.y, target.z)) {
      return null;
    }
    this.grid.add(target.x, target.y, target.z);
    this.onPlace?.(target);
    return target;
  }

  private lastPick: BlockPick | null = null;

  private updateHighlight(pick: BlockPick | null) {
    this.lastPick = pick;
    const nextKey = pick ? blockKey(pick.block.x, pick.block.y, pick.block.z) : null;
    if (nextKey === this.hoveredKey) {
      return;
    }
    this.hoveredKey = nextKey;
    this.clearHighlight();
    if (!pick) {
      return;
    }
    const size = this.blockSize;
    const geometry = new THREE.BoxGeometry(size * 1.01, size * 1.01, size * 1.01);
    const material = new THREE.MeshBasicMaterial({
      color: 0xffffff,
      transparent: true,
      opacity: 0.35,
      depthTest: false,
    });
    this.highlight = new THREE.Mesh(geometry, material);
    this.highlight.position.set(
      (pick.block.x + 0.5) * size,
      (pick.block.y + 0.5) * size,
      (pick.block.z + 0.5) * size,
    );
    this.scene.add(this.highlight);
  }

  private clearHighlight() {
    if (this.highlight) {
      this.scene.remove(this.highlight);
      this.highlight = null;
    }
  }
}
