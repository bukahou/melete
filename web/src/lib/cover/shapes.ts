import { TAU, type Camera, type Pen, type Point } from "./pen";

/** 几种画法共用的形体。坐标以画面中心为原点、半幅为 1，向下为正。 */

type CityOptions = {
  /** 一边几格 */
  cells?: number;
  /** 格与格之间空多少，0 到 1 */
  gap?: number;
  yaw?: number;
  pitch?: number;
  /** 每一格多高：x、z 是 -1 到 1 的位置，i、j 是第几格。0 = 空地 */
  height: (x: number, z: number, i: number, j: number) => number;
  /** 整块地多宽 */
  size?: number;
  /** 亮着的窗占几成 */
  lit?: number;
  /** 地面在画面上多低 */
  base?: number;
  /** 四周围一圈 */
  fence?: boolean;
  /** 每一格离地多高 */
  lift?: (i: number, j: number) => number;
};

type RidgeOptions = { y0?: number; y1?: number; x0?: number; x1?: number; amp?: number };

type ContourOptions = {
  x?: number;
  y?: number;
  radius?: number;
  /** 偏离圆形多少 */
  wobble?: number;
  /** 断开的地方占几成 */
  gaps?: number;
  /** 竖着拉长几倍 */
  stretch?: number;
  roughness?: number;
};

type FrameOptions = { arch?: boolean; dx?: number; dy?: number; twist?: number; dashed?: boolean };

/** 平放的一圈点，近处大而亮。y 是高度，r 是半径。 */
export const dottedRing = (pen: Pen, C: Camera, y: number, r: number, n: number, t: number, a: number, s = 1.1, j = 0) => {
  for (let i = 0; i < n; i++) {
    const o = (i / n) * TAU + j;
    const [x, Y, d] = C(Math.cos(o) * r, y, Math.sin(o) * r);
    pen.dot(x, Y, s * (0.55 + 0.7 * d), t * (0.35 + 0.75 * d), a * (0.18 + 0.9 * d * d));
  }
};

/** 一层层的点围成的圆筒，上下半径可以不同。 */
export const dottedDrum = (pen: Pen, C: Camera, x0: number, y0: number, r0: number, r1: number, hh: number, rows: number, a = 1, n = 96) => {
  for (let j = 0; j < rows; j++) {
    const q = j / (rows - 1);
    const r = r0 + (r1 - r0) * q;
    const y = y0 + hh * q;
    for (let i = 0; i < n; i++) {
      const o = ((i + (j % 2) * 0.5) / n) * TAU;
      const [x, Y, d] = C(x0 + Math.cos(o) * r, y, Math.sin(o) * r);
      const m = pen.noise(i * 0.16, j * 0.4);
      pen.dot(x, Y, 0.9 + m * 0.9, 0.25 + 0.75 * d * m + 0.1, a * (0.1 + 1.05 * d * d * (0.35 + m * 0.8)));
    }
    if (j === 0 || j === rows - 1 || j % 7 === 0) {
      const P = [];
      for (let i = 0; i <= 90; i++) {
        const o = (i / 90) * TAU;
        const [x, Y] = C(x0 + Math.cos(o) * r, y, Math.sin(o) * r);
        P.push([x, Y]);
      }
      pen.line(P, j === 0 ? 1.3 : 0.8, j === 0 ? 0.9 : 0.5, a * (j === 0 ? 0.85 : 0.35));
    }
  }
};

/** 斜着看下去的一片方块，面上有亮着的窗。 */
export function isometricCity(pen: Pen, options: CityOptions) {
  const { cells: n = 11, gap = 0.3, yaw = 0.78, pitch = -0.62, height, size: s = 2.5, lit = 0.34, base = 0.55, fence, lift } = options;
  const C = pen.camera(yaw, pitch);
  const c = pen.ctx;
  const L: [number, number, number][] = [];
  const u = s / n;
  for (let g = 0; g <= n * 2; g++) {
    const q = -s / 2 + (g * u) / 2;
    for (const P of [
      [C(q, base, -s / 2), C(q, base, s / 2)],
      [C(-s / 2, base, q), C(s / 2, base, q)],
    ])
      pen.line(P, 0.5, 0.2, 0.22);
  }
  for (let i = 0; i < n; i++)
    for (let j = 0; j < n; j++) {
      const H = height((i / (n - 1)) * 2 - 1, (j / (n - 1)) * 2 - 1, i, j);
      if (H > 0) L.push([i, j, H]);
    }
  const sy = Math.sin(yaw);
  const cy = Math.cos(yaw);
  L.sort((a, b) => b[0] * sy + b[1] * cy - (a[0] * sy + a[1] * cy));
  const q = (u * (1 - gap)) / 2;
  for (const [i, j, H] of L) {
    const x = -s / 2 + (i + 0.5) * u;
    const z = -s / 2 + (j + 0.5) * u;
    const b = base - (lift ? lift(i, j) : 0);
    const t = b - H;
    const v = [
      [x - q, z - q],
      [x + q, z - q],
      [x + q, z + q],
      [x - q, z + q],
    ];
    const T = v.map(([a, e]) => C(a, t, e));
    const B = v.map(([a, e]) => C(a, b, e));
    const face = (P: readonly Point[], a: number) => {
      c.globalCompositeOperation = "source-over";
      c.beginPath();
      pen.tracePath(P);
      c.closePath();
      c.fillStyle = pen.light ? `oklch(${0.975 - a * 0.05} .012 ${pen.hue})` : `oklch(${0.11 + a * 0.055} .022 ${pen.hue})`;
      c.fill();
      c.globalCompositeOperation = pen.light ? "multiply" : "lighter";
    };
    const d = 0.35 + 0.65 * T[0][2];
    const far = 0.25 + 0.75 * (i * sy + j * cy < 0 ? 1 : 1 - (i * sy + j * cy) / (n * (sy + cy)));
    const F = [
      [0, 1, 0],
      [3, 0, 1],
    ];
    for (const [a, e, m] of F) {
      const P = [T[a], T[e], B[e], B[a]];
      face(P, m ? 1 : 0.4);
      pen.line(P, 0.9, 0.62, 0.72 * far, true);
      const rows = Math.max(1, Math.round(H / (u * 0.19)));
      const cols = 4;
      for (let r = 0; r < rows; r++)
        for (let w = 0; w < cols; w++) {
          if (pen.random() > lit) continue;
          const f = (w + 0.7) / (cols + 0.4);
          const y = t + ((r + 0.6) / rows) * H;
          const p1 = v[a];
          const p2 = v[e];
          const [X, Y] = C(p1[0] + (p2[0] - p1[0]) * f, y, p1[1] + (p2[1] - p1[1]) * f);
          pen.square(X, Y, 1.25 + pen.random() * 0.8, 0.55 + pen.random() * 0.45, (0.5 + pen.random() * 0.5) * far);
        }
    }
    face(T, 1.25);
    pen.line(T, 1.15, 0.9, 0.95 * far, true);
  }
  if (fence) {
    const e = s / 2 + 0.1;
    const hh = 0.5;
    for (let r = 0; r < 9; r++) {
      const P = [
        [-e, -e],
        [e, -e],
        [e, e],
        [-e, e],
      ].map(([a, b]) => C(a, base - (r * hh) / 9, b));
      pen.line(P, r === 8 ? 1.1 : 0.5, r === 8 ? 0.95 : 0.5, r === 8 ? 0.9 : 0.22, true);
    }
    for (let i = 0; i < 40; i++)
      for (const [a, b] of [
        [-e + (i / 40) * 2 * e, -e],
        [-e, -e + (i / 40) * 2 * e],
      ])
        pen.line([C(a, base, b), C(a, base - hh, b)], 0.5, 0.5, 0.3);
  }
}

/** 一道压一道的山脊：每一道都把后面的挡住，越高越亮。 */
export const ridgeLines = (pen: Pen, n: number, height: (x: number, depth: number, row: number) => number, o: RidgeOptions = {}) => {
  const { y0 = -0.95, y1 = 1.25, x0 = -1.9, x1 = 1.5, amp = 0.5 } = o;
  const c = pen.ctx;
  for (let i = 0; i < n; i++) {
    const q = i / (n - 1);
    const y = y0 + (y1 - y0) * q;
    const P = [];
    for (let s = 0; s <= 150; s++) {
      const x = x0 + ((x1 - x0) * s) / 150;
      P.push([x, y - amp * height(x, q, i)]);
    }
    c.globalCompositeOperation = "source-over";
    c.beginPath();
    pen.tracePath(P);
    c.lineTo(pen.toX(x1), pen.toY(y1 + 1));
    c.lineTo(pen.toX(x0), pen.toY(y1 + 1));
    c.closePath();
    c.fillStyle = pen.light ? `oklch(.97 .012 ${pen.hue})` : `oklch(.115 .022 ${pen.hue})`;
    c.fill();
    c.globalCompositeOperation = pen.light ? "multiply" : "lighter";
    for (let s = 0; s < 150; s += 3) {
      const m = Math.min(1, height((P[s][0] + P[s + 1][0]) / 2, q, i) * 1.25);
      pen.line(P.slice(s, s + 4), 0.9 + m * 0.7, 0.3 + 0.68 * m, (0.22 + 0.78 * m) * (0.4 + 0.6 * q));
    }
  }
};

/** 一束线从 from 流向几个终点，线上带光点。终点的第三个数是散开多少。 */
export const threads = (pen: Pen, from: (i: number) => Point, tos: readonly Point[], n: number, { alpha = 0.26, sparks = 3 }: { alpha?: number; sparks?: number } = {}) => {
  for (let i = 0; i < n; i++) {
    const to = tos[i % tos.length];
    const s = from(i);
    const e = [to[0] + pen.gaussian(to[2] || 0.05) * 0.2, to[1] + pen.gaussian(to[2] || 0.05)];
    const a = [s[0] + (e[0] - s[0]) * 0.5 + pen.gaussian(0.02), s[1]];
    const b = [s[0] + (e[0] - s[0]) * 0.45, e[1]];
    pen.curve(s, a, b, e, 0.7, 0.35 + pen.random() * 0.5, alpha);
    for (let j = 0; j < sparks; j++) {
      const q = pen.random();
      const [x, y] = pen.pointOnCurve(s, a, b, e, q);
      pen.dot(x, y, 0.8 + pen.random() * 1.3, 0.7 + pen.random() * 0.3, 0.5 + pen.random() * 0.5);
    }
  }
};

/** 同心圆的节点，中间一个亮点。 */
export const hub = (pen: Pen, x: number, y: number, r: number, n = 5) => {
  for (let i = 0; i < n; i++) {
    const P = [];
    for (let a = 0; a <= 60; a++) {
      const o = (a / 60) * TAU;
      P.push([x + (Math.cos(o) * r * (i + 1)) / n, y + (Math.sin(o) * r * (i + 1)) / n]);
    }
    pen.line(P, i === n - 1 ? 1.2 : 0.6, 0.6 + 0.4 * (1 - i / n), i === n - 1 ? 0.9 : 0.45);
  }
  pen.dot(x, y, 3.4, 1, 1);
};

/** 一层层封闭的曲线，半径由角度与第几层定。 */
export const closedCurves = (pen: Pen, n: number, radius: (angle: number, progress: number, i: number) => number, lw = 0.7, a = 0.3, x = 0, y = 0) => {
  for (let i = 0; i < n; i++) {
    const P = [];
    for (let s = 0; s <= 260; s++) {
      const o = (s / 260) * TAU;
      const r = radius(o, i / n, i);
      P.push([x + Math.cos(o) * r, y + Math.sin(o) * r]);
    }
    pen.line(P, lw, 0.35 + 0.6 * ((i * 0.618) % 1), a);
  }
};

/** 断断续续的等高线。 */
export const brokenContours = (pen: Pen, n: number, options: ContourOptions = {}) => {
  const { x = 0, y = 0, radius: r = 1.5, wobble: w = 0.5, gaps: cut = 0.16, stretch: sq = 1.25, roughness: f = 1.3 } = options;
  for (let i = 1; i <= n; i++) {
    let P: Point[] = [];
    const q = (i / n) * r;
    for (let s = 0; s <= 220; s++) {
      const a = (s / 220) * TAU;
      const X = Math.cos(a) * q;
      const Y = Math.sin(a) * q * sq;
      const d = (pen.noise(X * f + 9, Y * f + 9) - 0.5) * w;
      const z = 1 + (d / Math.max(0.35, q)) * 0.8;
      const p = [x + X * z, y + Y * z];
      const gone = pen.noise(a * 2.6 + i * 3.1, i * 0.77) < cut;
      if (gone) {
        if (P.length > 2) pen.line(P, 1.5, 0.45 + 0.5 * pen.noise(i * 0.5, 3), 0.75);
        P = [];
      } else P.push(p);
    }
    if (P.length > 2) pen.line(P, 1.5, 0.45 + 0.5 * pen.noise(i * 0.5, 3), 0.75);
  }
};

/** 点阵的球，上面有几道弧线。 */
export const dottedGlobe = (pen: Pen, r: number, arcs: number, { rise = 0.6 }: { rise?: number } = {}) => {
  const C = pen.camera(0.5, -0.32);
  const land = (a: number, b: number) => pen.noise(a * 1.5 + 4, b * 2.4 + 7) * 0.65 + pen.noise(a * 3.6, b * 5) * 0.35;
  for (let j = 1; j < 64; j++) {
    const la = (j / 64) * Math.PI - Math.PI / 2;
    const m = Math.round(Math.cos(la) * 128);
    for (let i = 0; i < m; i++) {
      const lo = (i / m) * TAU;
      const [x, y, d] = C(Math.cos(la) * Math.cos(lo) * r, Math.sin(la) * r, Math.cos(la) * Math.sin(lo) * r);
      if (d < 0.44) continue;
      const g = land(lo, la) > 0.52;
      pen.dot(x, y, g ? 1.35 : 0.6, g ? 0.55 + 0.4 * d : 0.3, (g ? 0.95 : 0.3) * Math.min(1, (d - 0.4) * 3.4));
    }
  }
  const P = [];
  for (let s = 0; s <= 120; s++) P.push([Math.cos((s / 120) * TAU) * r * 1.03, Math.sin((s / 120) * TAU) * r * 1.03]);
  pen.line(P, 0.9, 0.6, 0.5);
  const pt = () => {
    const a = pen.random() * TAU;
    const b = (pen.random() - 0.5) * 2;
    return [Math.cos(b) * Math.cos(a), Math.sin(b), Math.cos(b) * Math.sin(a)];
  };
  for (let n = 0; n < arcs; n++) {
    const a = pt();
    const b = pt();
    const Q: [number, number][] = [];
    let D = 1;
    for (let s = 0; s <= 40; s++) {
      const q = s / 40;
      const v = a.map((c, i) => c * (1 - q) + b[i] * q);
      const l = Math.hypot(...v) || 1;
      const hh = r * (1 + 0.42 * Math.sin(q * Math.PI) * rise);
      const [x, y, d] = C((v[0] / l) * hh, (v[1] / l) * hh, (v[2] / l) * hh);
      Q.push([x, y]);
      D = Math.min(D, d);
    }
    if (D < 0.42) continue;
    pen.line(Q, 1, 0.85, 0.7);
    pen.dot(...Q[0], 2.6, 1, 1);
    pen.dot(...Q[40], 2.6, 1, 1);
  }
};

/** 由近到远一圈套一圈的框：拱门或圆洞。 */
export const nestedFrames = (pen: Pen, n: number, { arch, dx = 0, dy = 0, twist = 0, dashed }: FrameOptions = {}) => {
  for (let i = 0; i < n; i++) {
    const q = i / n;
    const s = 0.06 * Math.pow(34, q);
    const P = [];
    const tw = twist * q;
    for (let a = 0; a <= 90; a++) {
      const u = a / 90;
      let x;
      let y;
      if (arch) {
        x = u < 0.3 ? -1 : u > 0.7 ? 1 : -Math.cos(((u - 0.3) / 0.4) * Math.PI);
        y = u < 0.3 ? 1 - u / 0.3 : u > 0.7 ? (u - 0.7) / 0.3 : -Math.sin(((u - 0.3) / 0.4) * Math.PI);
      } else {
        x = Math.cos(u * TAU + tw);
        y = Math.sin(u * TAU + tw);
      }
      P.push([x * s + dx * (1 - q), y * s + dy * (1 - q)]);
    }
    for (let b = 0; b < 90; b += 5) {
      const g = pen.noise(b * 0.17 + i * 0.21, i * 0.33);
      pen.line(P.slice(b, b + (dashed ? 4 : 6)), 0.7 + q * 0.9, 0.3 + 0.7 * g * (1.1 - q * 0.5), (0.15 + 0.85 * g) * (0.4 + 0.6 * (1 - q * 0.6)));
    }
  }
};
