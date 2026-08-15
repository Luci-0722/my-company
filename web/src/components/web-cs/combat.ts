// 网页 CS - 射击战斗与胜负系统核心逻辑。
// 职责：弹药/换弹、命中检测、靶标管理、生命/得分、胜负判定、重开。
// 纯逻辑模块，不依赖 Three.js 或渲染实现，便于集成与测试。

/** 战斗状态。 */
export type CombatStatus = 'ready' | 'playing' | 'won' | 'lost';

/** 靶标（敌人）数据。 */
export type Target = {
  id: string;
  /** 世界坐标。 */
  x: number;
  y: number;
  z: number;
  /** 命中判定半径。 */
  radius: number;
  /** 是否存活。 */
  alive: boolean;
  /** 命中得分。 */
  score: number;
  /** 是否攻击玩家（false = 纯靶标）。 */
  hostile: boolean;
};

/** 武器配置。 */
export type WeaponConfig = {
  /** 弹匣容量。 */
  magSize: number;
  /** 初始备弹。 */
  reserveAmmo: number;
  /** 射击冷却（毫秒）。 */
  fireCooldownMs: number;
  /** 换弹耗时（毫秒）。 */
  reloadTimeMs: number;
};

/** 战斗配置。 */
export type CombatConfig = {
  weapon: WeaponConfig;
  /** 玩家初始生命。 */
  playerHealth: number;
  /** 胜利所需命中数。 */
  winScore: number;
  /** 被敌人击中一次扣血。 */
  damagePerHit: number;
};

/** 默认配置（突击步枪）。 */
export const DEFAULT_COMBAT_CONFIG: CombatConfig = {
  weapon: {
    magSize: 30,
    reserveAmmo: 90,
    fireCooldownMs: 120,
    reloadTimeMs: 1500,
  },
  playerHealth: 100,
  winScore: 10,
  damagePerHit: 10,
};

/** 射线与球体求交（命中检测纯函数）。 */
export function rayHitsSphere(
  origin: { x: number; y: number; z: number },
  direction: { x: number; y: number; z: number },
  center: { x: number; y: number; z: number },
  radius: number,
): boolean {
  const dx = center.x - origin.x;
  const dy = center.y - origin.y;
  const dz = center.z - origin.z;
  // 投影 t = dot(center-origin, direction)
  const t = dx * direction.x + dy * direction.y + dz * direction.z;
  if (t < 0) {
    return false;
  }
  // 最近点距离平方
  const closestX = origin.x + direction.x * t - center.x;
  const closestY = origin.y + direction.y * t - center.y;
  const closestZ = origin.z + direction.z * t - center.z;
  const distSq = closestX * closestX + closestY * closestY + closestZ * closestZ;
  return distSq <= radius * radius;
}

/**
 * CombatSystem 管理一次对局的全部战斗状态。
 * 渲染层负责：创建/移除靶标 Mesh、玩家受击表现、HUD 刷新；本类只维护数据与规则。
 */
export class CombatSystem {
  readonly config: CombatConfig;
  status: CombatStatus = 'ready';

  // 弹药
  magAmmo: number;
  reserveAmmo: number;
  reloading = false;
  reloadEndAt = 0;
  private lastFireAt = -Infinity;

  // 生命 / 得分
  health: number;
  score = 0;

  // 靶标
  targets: Target[] = [];

  /** 当前时间源（毫秒），可注入以便测试。 */
  private nowMs: () => number;

  constructor(config: Partial<CombatConfig> = {}, nowMs: () => number = () => performance.now()) {
    this.config = {
      weapon: { ...DEFAULT_COMBAT_CONFIG.weapon, ...(config.weapon ?? {}) },
      playerHealth: config.playerHealth ?? DEFAULT_COMBAT_CONFIG.playerHealth,
      winScore: config.winScore ?? DEFAULT_COMBAT_CONFIG.winScore,
      damagePerHit: config.damagePerHit ?? DEFAULT_COMBAT_CONFIG.damagePerHit,
    };
    this.magAmmo = this.config.weapon.magSize;
    this.reserveAmmo = this.config.weapon.reserveAmmo;
    this.health = this.config.playerHealth;
    this.nowMs = nowMs;
  }

  /** 开始新对局（重置全部状态）。 */
  restart(targets: Target[] = []): void {
    this.status = 'playing';
    this.magAmmo = this.config.weapon.magSize;
    this.reserveAmmo = this.config.weapon.reserveAmmo;
    this.reloading = false;
    this.reloadEndAt = 0;
    this.lastFireAt = -Infinity;
    this.health = this.config.playerHealth;
    this.score = 0;
    this.targets = targets;
  }

  /** 设置靶标列表（可随时替换/补充）。 */
  setTargets(targets: Target[]): void {
    this.targets = targets;
  }

  /** 当前是否可开火（playing 状态、不在换弹、弹匣非空、冷却结束）。 */
  canFire(): boolean {
    if (this.status !== 'playing' || this.reloading) {
      return false;
    }
    if (this.magAmmo <= 0) {
      return false;
    }
    return this.nowMs() - this.lastFireAt >= this.config.weapon.fireCooldownMs;
  }

  /** 发射一枪：扣弹药、返回射击是否成功。 */
  fire(): boolean {
    if (!this.canFire()) {
      return false;
    }
    this.magAmmo -= 1;
    this.lastFireAt = this.nowMs();
    if (this.magAmmo === 0) {
      // 弹匣打空自动进入换弹
      this.startReload();
    }
    return true;
  }

  /** 开始换弹；备弹为空或正在换弹时返回 false。 */
  startReload(): boolean {
    if (this.reloading || this.reserveAmmo <= 0 || this.magAmmo >= this.config.weapon.magSize) {
      return false;
    }
    this.reloading = true;
    this.reloadEndAt = this.nowMs() + this.config.weapon.reloadTimeMs;
    return true;
  }

  /** 每帧调用，处理换弹完成、敌人攻击等随时间推进的逻辑。 */
  tick(dtMs: number): void {
    if (this.status !== 'playing') {
      return;
    }
    if (this.reloading && this.nowMs() >= this.reloadEndAt) {
      const need = this.config.weapon.magSize - this.magAmmo;
      const take = Math.min(need, this.reserveAmmo);
      this.magAmmo += take;
      this.reserveAmmo -= take;
      this.reloading = false;
    }
    // 敌人攻击：存活且敌对的靶标按固定节奏射击（简单概率模型）
    const hostileAlive = this.targets.filter((t) => t.alive && t.hostile);
    if (hostileAlive.length > 0) {
      // 每 100ms 每个敌人 6% 概率命中玩家（简化，渲染层可替换为真实子弹检测）
      const shots = Math.floor(dtMs / 100);
      for (let i = 0; i < shots; i++) {
        for (const target of hostileAlive) {
          if (Math.random() < 0.06) {
            this.damagePlayer(this.config.damagePerHit);
            if (this.status !== 'playing') {
              return;
            }
          }
        }
      }
    }
  }

  /** 玩家受击扣血；生命归零则失败。 */
  damagePlayer(amount: number): void {
    if (this.status !== 'playing') {
      return;
    }
    this.health = Math.max(0, this.health - amount);
    if (this.health <= 0) {
      this.status = 'lost';
    }
  }

  /**
   * 检测射线命中的存活靶标，返回命中的第一个靶标（按距离排序由调用方决定）。
   * 命中后靶标死亡、得分增加；达到胜利分数则胜利。
   */
  resolveShot(
    origin: { x: number; y: number; z: number },
    direction: { x: number; y: number; z: number },
    predicate?: (target: Target) => boolean,
  ): Target | null {
    if (this.status !== 'playing') {
      return null;
    }
    let best: Target | null = null;
    let bestDist = Infinity;
    for (const target of this.targets) {
      if (!target.alive) {
        continue;
      }
      if (predicate && !predicate(target)) {
        continue;
      }
      if (!rayHitsSphere(origin, direction, { x: target.x, y: target.y, z: target.z }, target.radius)) {
        continue;
      }
      const distSq = (target.x - origin.x) ** 2 + (target.y - origin.y) ** 2 + (target.z - origin.z) ** 2;
      if (distSq < bestDist) {
        bestDist = distSq;
        best = target;
      }
    }
    if (!best) {
      return null;
    }
    best.alive = false;
    this.score += best.score;
    if (this.score >= this.config.winScore) {
      this.status = 'won';
    }
    return best;
  }

  /** 重新生成一个靶标（靶场模式用），返回新靶标。 */
  spawnTarget(partial: Partial<Target> & { x: number; y: number; z: number }): Target {
    const target: Target = {
      id: partial.id ?? `target-${this.targets.length + 1}`,
      x: partial.x,
      y: partial.y,
      z: partial.z,
      radius: partial.radius ?? 0.5,
      alive: true,
      score: partial.score ?? 1,
      hostile: partial.hostile ?? true,
    };
    this.targets.push(target);
    return target;
  }

  /** 换弹进度 0~1（未换弹时 0）。 */
  reloadProgress(): number {
    if (!this.reloading) {
      return 0;
    }
    const elapsed = this.nowMs() - (this.reloadEndAt - this.config.weapon.reloadTimeMs);
    return Math.min(1, Math.max(0, elapsed / this.config.weapon.reloadTimeMs));
  }
}
