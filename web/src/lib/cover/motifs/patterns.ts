import { TAU, type Motif } from "../pen";
import { hub, closedCurves } from "../shapes";

// 画法：铺满整幅的纹理。名字说的是画出来的样子，与任何题库无关

const strokes: Motif = (pen) => {
  const inL = (x: number, y: number) => {
    const a = Math.abs(x - (-0.34 + (y + 0.95) * 0.43)) < 0.15 && y > -0.95 && y < 0.95;
    const b = Math.abs(x - (0.02 - (y + 0.02) * 0.44)) < 0.135 && y > -0.02 && y < 0.95;
    const c = y < -0.78 && y > -0.95 && x < -0.2 && x > -0.56;
    return a || b || c;
  };
  for (let i = 0; i < 120; i++) {
    const y = -1.9 + i * 0.033;
    let P = [];
    let st = null;
    for (let s = 0; s <= 300; s++) {
      const x = -2 + s * 0.0125;
      const Y = y + 0.06 * (pen.noise(x * 1.3 + 3, y * 2) - 0.5) + x * 0.1;
      const q = inL(x, Y);
      if (q !== st && P.length) {
        P.push([x, Y]);
        pen.line(P, st ? 1.9 : 0.6, st ? 0.9 : 0.32, st ? 0.95 : 0.3);
        P = [];
      }
      P.push([x, Y]);
      st = q;
    }
    pen.line(P, st ? 1.9 : 0.6, st ? 0.9 : 0.32, st ? 0.95 : 0.3);
  }
  for (let i = 0; i < 220; i++) {
    const a = pen.random() * TAU;
    const r = 0.25 + pen.random() * 1.3;
    pen.dot(0.3 + Math.cos(a) * r, -0.5 + Math.sin(a) * r, 0.5 + pen.random() * 1.5, 1, pen.random() * 0.8 * (1.4 - r));
  }
};

const halftone: Motif = (pen) => {
  for (let j = 0; j < 78; j++)
    for (let i = 0; i < 92; i++) {
      const x = -1.9 + i * 0.042 + (j % 2) * 0.021;
      const y = -1.6 + j * 0.042;
      const m = Math.pow(pen.noise(i * 0.1 + 2, j * 0.1), 2.4) + 0.25 * pen.noise(i * 0.4, j * 0.4) * pen.noise(i * 0.06, j * 0.06 + 6);
      pen.square(x, y, 0.35 + m * 3.1, 0.2 + m * 1.05, 0.22 + m * 0.95);
    }
};

const punchedRows: Motif = (pen) => {
  for (let j = 0; j < 46; j++) {
    const y = -1.45 + j * 0.064;
    pen.dot(-0.98, y, 1.6, 0.9, 0.8);
    let x = -0.88;
    const e = -0.2 + 1.9 * pen.noise(j * 0.35, 2);
    while (x < e) {
      const l = 0.02 + pen.random() * 0.15;
      const m = pen.noise(x * 2 + 3, j * 0.3);
      pen.line(
        [
          [x, y],
          [Math.min(e, x + l), y],
        ],
        2,
        0.25 + 0.75 * m,
        0.2 + 0.8 * m * m,
      );
      x += l + 0.024;
    }
  }
};

const bricks: Motif = (pen) => {
  for (let j = 0; j < 30; j++)
    for (let i = 0; i < 14; i++) {
      const x = -1.6 + i * 0.24 + (j % 2) * 0.12;
      const y = -1.5 + j * 0.105;
      const m = pen.noise(i * 0.5, j * 0.3);
      for (let q = 0; q < 5; q++)
        pen.line(
          [
            [x, y + q * 0.018],
            [x + 0.2, y + q * 0.018],
          ],
          0.6,
          0.25 + 0.7 * m,
          0.14 + 0.6 * m * m,
        );
      if (m > 0.68)
        pen.line(
          [
            [x, y - 0.005],
            [x + 0.2, y - 0.005],
            [x + 0.2, y + 0.08],
            [x, y + 0.08],
          ],
          1,
          0.95,
          0.8,
          true,
        );
    }
};

const lens: Motif = (pen) => {
  for (let j = 0; j < 62; j++)
    for (let i = 0; i < 62; i++) {
      let x = -1.6 + i * 0.053;
      let y = -1.6 + j * 0.053;
      const dx = x - 0.05;
      const dy = y + 0.12;
      const d = Math.hypot(dx, dy);
      const inn = d < 0.62;
      const m = pen.noise(i * 0.33, j * 0.33);
      if (inn) {
        const z = 1.5 - (0.5 * d) / 0.62;
        x = 0.05 + dx * z;
        y = -0.12 + dy * z;
        if (Math.hypot(x - 0.05, y + 0.12) > 0.62) continue;
      }
      pen.dot(x, y, inn ? 1.2 + m * 2 : 0.7, inn ? 0.4 + 0.6 * m : 0.3, inn ? 0.5 + 0.5 * m : 0.34);
    }
  for (let r = 0; r < 6; r++) closedCurves(pen, 1, () => 0.64 + r * 0.014, 1, 0.8, 0.05, -0.12);
  for (let i = 0; i < 9; i++)
    pen.line(
      [
        [0.52 + i * 0.012, 0.34 - i * 0.012],
        [1.15 + i * 0.012, 0.98 - i * 0.012],
      ],
      1,
      0.8,
      0.6,
    );
};

const scanline: Motif = (pen) => {
  for (let j = 0; j < 74; j++) {
    const y = -1.6 + j * 0.044;
    const b = Math.exp(-Math.pow((y + 0.15) * 3.4, 2));
    let x = -1.6;
    while (x < 1.6) {
      const l = 0.012 + pen.random() * 0.09;
      pen.line(
        [
          [x, y],
          [x + l, y],
        ],
        1 + b * 1.2,
        0.25 + 0.75 * b,
        0.16 + 0.84 * b * pen.random(),
      );
      x += l + 0.02;
    }
  }
  pen.line(
    [
      [-1.9, -0.15],
      [1.9, -0.15],
    ],
    1.4,
    1,
    1,
  );
};

const sliders: Motif = (pen) => {
  for (let j = 0; j < 22; j++) {
    const y = -1.45 + j * 0.135;
    const v = -0.9 + 1.9 * pen.noise(j * 0.55, 4);
    for (let i = 0; i < 84; i++) {
      const x = -1.25 + i * 0.03;
      const on = x < v;
      pen.line(
        [
          [x, y - (i % 10 === 0 ? 0.036 : 0.02)],
          [x, y + (i % 10 === 0 ? 0.036 : 0.02)],
        ],
        0.9,
        on ? 0.45 + 0.5 * pen.noise(i * 0.1, j) : 0.3,
        on ? 0.75 : 0.26,
      );
    }
    hub(pen, v, y, 0.05, 4);
  }
};

const textRows: Motif = (pen) => {
  for (let j = 0; j < 58; j++) {
    const y = -1.6 + j * 0.056;
    const hit = [17, 18, 26, 33, 34].includes(j);
    let x = -1.5 + (j % 7 === 0 ? 0 : 0.12 * (1 + (j % 3)));
    const e = 0.1 + 1.5 * pen.noise(j * 0.7, 2);
    while (x < e) {
      const l = 0.03 + pen.random() * 0.14;
      pen.line(
        [
          [x, y],
          [x + l, y],
        ],
        hit ? 2.4 : 1.5,
        hit ? 0.95 : 0.3 + 0.25 * pen.random(),
        hit ? 1 : 0.42,
      );
      x += l + 0.03;
    }
  }
  for (let c = 0; c < 7; c++)
    for (let q = 0; q < 7; q++)
      pen.line(
        [
          [-0.95 + c * 0.34 + q * 0.014, -1.7],
          [-0.95 + c * 0.34 + q * 0.014, 1.7],
        ],
        0.5,
        0.5,
        0.12,
      );
};

const hatch: Motif = (pen) => {
  for (let s = 0; s < 2; s++)
    for (let i = 0; i < 44; i++) {
      const q = -1.6 + i * 0.075;
      const a = s ? 0.5 : -0.5;
      pen.line(
        [
          [q - 2 * Math.sin(a), -2 * Math.cos(a)],
          [q + 2 * Math.sin(a), 2 * Math.cos(a)],
        ],
        0.7,
        0.35 + 0.5 * pen.noise(i * 0.4, s * 5),
        0.34,
      );
    }
  for (let i = 0; i < 900; i++) {
    const x = pen.gaussian(0.42);
    const y = (pen.random() - 0.5) * 3.3;
    pen.square(x * 0.5, y, 0.6 + pen.random() * 2, 0.5 + 0.5 * pen.random(), pen.random() * (1 - Math.abs(x) * 0.6));
  }
};

const trail: Motif = (pen) => {
  for (let w = 0; w < 46; w++) {
    for (let i = 0; i < 220; i++) {
      const q = i / 220;
      const y = 1.6 - q * 3.2;
      const s = 1.25 - q * 0.95;
      const x = Math.sin(q * 6.6 + 0.4) * 0.72 * s + (w - 22.5) * 0.0165 * s;
      const m = pen.noise(w * 0.35, i * 0.12);
      if (m > 0.45) pen.dot(x, y, (0.5 + 1.5 * m) * s, 0.3 + 0.7 * m * (1 - Math.abs(w - 22.5) / 34), (m - 0.3) * 1.5);
    }
  }
};

const snowflake: Motif = (pen) => {
  const br = (x: number, y: number, a: number, l: number, d: number) => {
    if (d < 0 || l < 0.018) return;
    const X = x + Math.cos(a) * l;
    const Y = y + Math.sin(a) * l;
    pen.line(
      [
        [x, y],
        [X, Y],
      ],
      0.5 + d * 0.42,
      0.45 + 0.13 * d,
      0.4 + 0.13 * d,
    );
    const n = 5;
    if (d > 0)
      for (let i = 1; i <= n; i++) {
        const q = i / n;
        const s = l * 0.46 * (1.05 - q * 0.72);
        br(x + (X - x) * q, y + (Y - y) * q, a + 1.047, s, d - 1);
        br(x + (X - x) * q, y + (Y - y) * q, a - 1.047, s, d - 1);
      }
  };
  for (let i = 0; i < 6; i++) br(0, 0, i * 1.047 - 1.571, 1.12, 3);
  for (let i = 0; i < 420; i++) pen.dot(pen.gaussian(1), pen.gaussian(1), 0.4 + pen.random() * 1.6, 0.9, pen.random() * 0.7);
};

export const PATTERNS_MOTIFS = {
  strokes,
  halftone,
  "punched-rows": punchedRows,
  bricks,
  lens,
  scanline,
  sliders,
  "text-rows": textRows,
  hatch,
  trail,
  snowflake,
};
