import { TAU, type Motif } from "../pen";
import { ridgeLines, closedCurves, nestedFrames } from "../shapes";

// 画法：平面、曲面、隧道。名字说的是画出来的样子，与任何题库无关

const sheets: Motif = (pen) => {
  const C = pen.camera(0.62, -0.56);
  for (let p = 0; p < 9; p++) {
    const y = 0.75 - p * 0.19;
    for (let i = 0; i <= 30; i++) {
      const q = -1 + i / 15;
      const m = pen.noise(i * 0.3, p * 2);
      pen.line([C(q, y, -1), C(q, y, 1)], 0.6, 0.3 + 0.5 * m, 0.12 + 0.2 * m * (p / 8));
      pen.line([C(-1, y, q), C(1, y, q)], 0.6, 0.3 + 0.5 * m, 0.12 + 0.2 * m * (p / 8));
    }
    for (let i = 0; i < 90; i++) {
      const [x, Y] = C(-1 + Math.floor(pen.random() * 30) / 15, y, -1 + Math.floor(pen.random() * 30) / 15);
      pen.square(x, Y, 1 + pen.random(), 0.9, 0.3 + 0.7 * pen.random());
    }
    pen.line(
      [
        [-1, -1],
        [1, -1],
        [1, 1],
        [-1, 1],
      ].map(([a, b]) => C(a, y, b)),
      1.1,
      0.85,
      0.7,
      true,
    );
  }
};

const floors: Motif = (pen) => {
  const C = pen.camera(0.785, -0.6);
  for (let p = 0; p < 6; p++) {
    const y = 0.85 - p * 0.34;
    for (let i = 0; i <= 22; i++) {
      const q = -0.95 + i * 0.0864;
      const m = 0.2 + 0.8 * pen.noise(i * 0.4, p * 3);
      pen.line([C(q, y, -0.95), C(q, y, 0.95)], 0.7, 0.3 + 0.5 * m, 0.34 * m * (0.35 + p * 0.13));
      pen.line([C(-0.95, y, q), C(0.95, y, q)], 0.7, 0.3 + 0.5 * m, 0.34 * m * (0.35 + p * 0.13));
    }
    for (let i = 0; i < 46; i++) {
      const a = -0.95 + Math.floor(pen.random() * 22) * 0.0864;
      const b = -0.95 + Math.floor(pen.random() * 22) * 0.0864;
      pen.line([C(a, y, b), C(a + 0.0864, y, b), C(a + 0.0864, y, b + 0.0864), C(a, y, b + 0.0864)], 1.1, 0.9, 0.8, true);
      if (p < 5 && pen.random() < 0.5) pen.line([C(a, y, b), C(a, y - 0.34, b)], 0.5, 0.6, 0.4);
    }
    pen.line(
      [
        [-0.95, -0.95],
        [0.95, -0.95],
        [0.95, 0.95],
        [-0.95, 0.95],
      ].map(([a, b]) => C(a, y, b)),
      1.2,
      0.9,
      0.8,
      true,
    );
  }
};

const dome: Motif = (pen) => {
  const C = pen.camera(0.2, -0.5);
  const r = 1.06;
  for (let i = -16; i <= 16; i++)
    for (let j = -16; j <= 16; j++) {
      const x = (i + (j & 1) * 0.5) * 0.118;
      const z = j * 0.102;
      const q = x * x + z * z;
      if (q > 1) continue;
      const f = (X: number, Z: number) => {
        const s = Math.min(1, X * X + Z * Z);
        return C(X * r, 0.42 - Math.sqrt(1 - s) * r, Z * r);
      };
      const P = [];
      for (let a = 0; a < 6; a++) P.push(f(x + Math.sin(a * 1.047) * 0.062, z + Math.cos(a * 1.047) * 0.062));
      const m = pen.noise(i * 0.4 + 8, j * 0.4 + 8);
      pen.line(P, 0.8, 0.3 + 0.65 * m, 0.2 + 0.75 * m * m, true);
      if (pen.random() < 0.1) {
        const [dotX, dotY, nearness] = f(x, z);
        pen.dot(dotX, dotY, nearness, 1);
      }
    }
  for (let i = 0; i < 90; i++) {
    const a = -2.5 + pen.random() * 1.9;
    const e = 0.98 + pen.random() * 0.05;
    const l = 0.3 + pen.random() * 1;
    pen.line(
      [
        [Math.cos(a) * e, Math.sin(a) * e * 0.95 + 0.14],
        [Math.cos(a) * (e + l), Math.sin(a) * (e + l) * 0.95 + 0.14],
      ],
      0.7,
      0.8,
      0.4,
    );
    pen.dot(Math.cos(a) * e, Math.sin(a) * e * 0.95 + 0.14, 1.7, 1, 0.9);
  }
};

const archway: Motif = (pen) => {
  nestedFrames(pen, 46, { arch: true, dy: 0.1 });
  for (let i = 0; i < 240; i++) {
    const q = Math.pow(pen.random(), 1.6);
    const s = 0.06 * Math.pow(34, q);
    pen.square((pen.random() - 0.5) * 1.5 * s, (0.35 + 0.6 * pen.random()) * s + 0.1 * (1 - q), 0.5 + q * 2, 0.9, 0.3 + 0.7 * pen.random());
  }
};

const bore: Motif = (pen) => {
  nestedFrames(pen, 54, { twist: 2.2, dashed: true, dx: 0.1 });
  for (let i = 0; i < 46; i++) {
    const a = (i / 46) * TAU;
    pen.line(
      [
        [Math.cos(a) * 0.1 + 0.1, Math.sin(a) * 0.1],
        [Math.cos(a + 1.2) * 2.2, Math.sin(a + 1.2) * 2.2],
      ],
      0.5,
      0.5,
      0.14,
    );
  }
  for (let i = 0; i < 160; i++) pen.dot(0.1 + pen.gaussian(0.03), pen.gaussian(0.03), 1 + pen.random() * 2, 1, 0.5);
};

const peaks: Motif = (pen) =>
  ridgeLines(
    pen,
    44,
    (x, q, i) => {
      const e = Math.exp(-Math.pow((x - 0.05) * 1.9, 2));
      return 0.05 * pen.noise(x * 16 + i * 3, i) + e * (0.25 + 0.9 * Math.pow(pen.noise(x * 7 + i * 1.7, i * 0.45), 2.2));
    },
    { amp: 0.62 },
  );

const ripples: Motif = (pen) => {
  closedCurves(pen, 26, (o, q) => 0.02 + 0.5 * q, 0.9, 0.5, 0.1, -0.72);
  ridgeLines(pen, 46, (x, q, i) => 0.1 + 0.5 * pen.noise(x * 1.8 + i * 0.16, i * 0.24) * (0.3 + q) + 0.06 * Math.sin(x * 26 + i * 2) * q, {
    amp: 0.36,
    y0: -0.42,
  });
};

const curtain: Motif = (pen) => {
  for (let c = 0; c < 4; c++)
    for (let i = 0; i < 330; i++) {
      const x = -1.9 + i * 0.0107;
      const p = Math.sin(x * 1.9 + c * 1.3) * 0.26 + Math.sin(x * 4.1 + c * 2) * 0.09;
      const y = 0.5 - c * 0.3 + p;
      const l = (0.35 + 0.85 * pen.noise(x * 3 + c * 7, c)) * (1.15 - c * 0.12);
      const m = pen.noise(x * 9 + c * 3, 1);
      const c2 = pen.ctx;
      const g = c2.createLinearGradient(0, pen.toY(y), 0, pen.toY(y - l));
      g.addColorStop(0, pen.color(0.95, 0.62 * m + 0.1));
      g.addColorStop(0.25, pen.color(0.6, 0.34 * m));
      g.addColorStop(1, pen.color(0.3, 0));
      c2.strokeStyle = g;
      c2.lineWidth = Math.max(0.6, 1.5 * pen.px);
      c2.beginPath();
      c2.moveTo(pen.toX(x), pen.toY(y));
      c2.lineTo(pen.toX(x + 0.05), pen.toY(y - l));
      c2.stroke();
    }
  for (let i = 0; i < 260; i++) pen.dot(pen.gaussian(1.3), -1.5 + pen.random() * 1.9, 0.4 + pen.random(), 1, pen.random() * 0.6);
};

const honeycomb: Motif = (pen) => {
  for (let i = -13; i <= 13; i++)
    for (let j = -15; j <= 15; j++) {
      const x = (i + (j & 1) * 0.5) * 0.135;
      const y = j * 0.117;
      const d = Math.hypot(x, y);
      const m = Math.exp(-d * d * 1.5) * 0.75 + 0.35 * pen.noise(i * 0.5 + 9, j * 0.5 + 9);
      const P = [];
      for (let a = 0; a < 6; a++) P.push([x + Math.sin(a * 1.047) * 0.066, y + Math.cos(a * 1.047) * 0.066]);
      pen.line(P, 0.8, 0.3 + 0.65 * m, 0.14 + 0.85 * m * m, true);
      if (pen.random() < m * 0.7) pen.dot(x, y, 0.8 + 2.6 * m, 0.95, 0.85);
    }
};

export const SURFACES_MOTIFS = { sheets, floors, dome, archway, bore, peaks, ripples, curtain, honeycomb };
