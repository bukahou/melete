/**
 * 画封面用的笔：把「以画面中心为原点、以半幅为 1」的坐标换成像素，再落成点、方块、折线、曲线。
 *
 * 一张封面只由三样决定：画法、色相、种子。随机数全部从种子来，所以同样的三样在哪台机器上画出来都一样；
 * ⛔ 画法里不用 Math.random、不看时间。
 */
export const TAU = Math.PI * 2;

/** 画在哪种画布上都行：页面上的，或者后台线程里的。 */
export type CoverContext = CanvasRenderingContext2D | OffscreenCanvasRenderingContext2D;

/** 平面上的点。多出来的分量（相机给的远近）会被忽略。 */
export type Point = readonly number[];
/** 三维里的点投到画面上：横、纵，以及 0（远）到 1（近）。 */
export type Camera = (x: number, y: number, z: number) => [x: number, y: number, nearness: number];

/** 一种画法：拿着笔画完一张。 */
export type Motif = (pen: Pen) => void;

export type PenSetup = {
  ctx: CoverContext;
  width: number;
  height: number;
  /** 画面中心，像素 */
  centerX: number;
  centerY: number;
  /** 一个单位有多少像素 */
  unit: number;
  hue: number;
  seed: number;
  light: boolean;
};

export type Pen = ReturnType<typeof createPen>;

/** 32 位整数做种子的伪随机数（mulberry32）。 */
export function seededRandom(seed: number): () => number {
  let state = seed;
  return () => {
    state |= 0;
    state = (state + 0x6d2b79f5) | 0;
    let t = Math.imul(state ^ (state >>> 15), 1 | state);
    t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t;
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}

export function createPen({ ctx, width, height, centerX, centerY, unit, hue: familyHue, seed, light }: PenSetup) {
  const random = seededRandom(seed);
  // 同一类考点同一个色相，每张再偏一点点，挨在一起才分得开
  const hue = familyHue + (seed % 19) - 9;

  const lattice = Array.from({ length: 256 }, () => random());
  const corner = (x: number, y: number) => lattice[((x & 15) * 17 + (y & 15) * 31 + ((x >> 4) & 7) * 5 + ((y >> 4) & 7) * 3) & 255];

  /** 线宽与点的大小按 260 像素的半幅定，小图上等比缩小 */
  const px = unit / 260;
  const toX = (x: number) => centerX + x * unit;
  const toY = (y: number) => centerY + y * unit;

  /** tone 0（暗）到 1（亮）。深色底上是光、浅色底上是墨，亮处接近白（或黑），颜色只在中间调里。 */
  const color = (tone: number, alpha = 1) =>
    light
      ? `oklch(${(0.74 - 0.5 * tone).toFixed(3)} ${(0.045 + 0.1 * (1 - Math.abs(tone - 0.5) * 1.1)).toFixed(3)} ${(hue + 24 * (0.5 - tone)).toFixed(1)} / ${alpha.toFixed(3)})`
      : `oklch(${(0.42 + 0.54 * tone).toFixed(3)} ${(0.03 + 0.115 * (1 - Math.abs(tone - 0.42) * 1.35)).toFixed(3)} ${(hue + 34 * (0.5 - tone)).toFixed(1)} / ${alpha.toFixed(3)})`;

  return {
    ctx,
    width,
    height,
    unit,
    px,
    hue,
    light,
    toX,
    toY,
    color,
    random,
    /** 平滑的二维噪声，0 到 1 */
    noise(x: number, y: number): number {
      const a = Math.floor(x);
      const b = Math.floor(y);
      const u = x - a;
      const v = y - b;
      const s = u * u * (3 - 2 * u);
      const t = v * v * (3 - 2 * v);
      return (corner(a, b) * (1 - s) + corner(a + 1, b) * s) * (1 - t) + (corner(a, b + 1) * (1 - s) + corner(a + 1, b + 1) * s) * t;
    },
    /** 近似正态分布，中心 0 */
    gaussian(spread = 1): number {
      let sum = 0;
      for (let i = 0; i < 6; i++) sum += random();
      return (sum / 6 - 0.5) * 3.4 * spread;
    },
    dot(x: number, y: number, radius: number, tone: number, alpha = 1): void {
      ctx.fillStyle = color(tone, alpha);
      ctx.beginPath();
      ctx.arc(toX(x), toY(y), Math.max(0.35, radius * px), 0, TAU);
      ctx.fill();
    },
    square(x: number, y: number, radius: number, tone: number, alpha = 1): void {
      const side = Math.max(0.7, radius * px * 2);
      ctx.fillStyle = color(tone, alpha);
      ctx.fillRect(toX(x) - side / 2, toY(y) - side / 2, side, side);
    },
    line(points: readonly Point[], lineWidth: number, tone: number, alpha = 1, closed = false): void {
      ctx.strokeStyle = color(tone, alpha);
      ctx.lineWidth = Math.max(0.45, lineWidth * px);
      ctx.beginPath();
      tracePath(points);
      if (closed) ctx.closePath();
      ctx.stroke();
    },
    /** 只描路径，不落笔：给要填色的块用 */
    tracePath,
    /** 三次贝塞尔曲线 */
    curve(from: Point, control1: Point, control2: Point, to: Point, lineWidth: number, tone: number, alpha: number): void {
      ctx.strokeStyle = color(tone, alpha);
      ctx.lineWidth = Math.max(0.45, lineWidth * px);
      ctx.beginPath();
      ctx.moveTo(toX(from[0]), toY(from[1]));
      ctx.bezierCurveTo(toX(control1[0]), toY(control1[1]), toX(control2[0]), toY(control2[1]), toX(to[0]), toY(to[1]));
      ctx.stroke();
    },
    /** 那条曲线上 t（0 到 1）处的点 */
    pointOnCurve(from: Point, control1: Point, control2: Point, to: Point, t: number): [number, number] {
      const m = 1 - t;
      const at = (axis: 0 | 1) => m * m * m * from[axis] + 3 * m * m * t * control1[axis] + 3 * m * t * t * control2[axis] + t * t * t * to[axis];
      return [at(0), at(1)];
    },
    /** 一台看着原点的相机：先左右转 yaw，再上下转 pitch */
    camera(yaw: number, pitch: number): Camera {
      const cosYaw = Math.cos(yaw);
      const sinYaw = Math.sin(yaw);
      const cosPitch = Math.cos(pitch);
      const sinPitch = Math.sin(pitch);
      return (x, y, z) => {
        const turnedX = x * cosYaw - z * sinYaw;
        const turnedZ = x * sinYaw + z * cosYaw;
        const screenY = y * cosPitch - turnedZ * sinPitch;
        const distance = y * sinPitch + turnedZ * cosPitch;
        const scale = 3.2 / (3.2 + distance);
        return [turnedX * scale, screenY * scale, Math.max(0, Math.min(1, 0.5 - distance * 0.42))];
      };
    },
  };

  function tracePath(points: readonly Point[]): void {
    points.forEach(([x, y], i) => (i ? ctx.lineTo(toX(x), toY(y)) : ctx.moveTo(toX(x), toY(y))));
  }
}
