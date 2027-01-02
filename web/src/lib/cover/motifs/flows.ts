import { TAU, type Motif } from "../pen";
import { dottedRing, threads, hub, closedCurves, brokenContours } from "../shapes";

// 画法：一束束的线。名字说的是画出来的样子，与任何题库无关

const cascade: Motif = (pen) => {
  const E = Array.from({ length: 9 }, (_, i) => [-1.35 + i * 0.34, 1.25, 0.05]);
  threads(pen, () => [pen.gaussian(0.17), -0.28 + pen.gaussian(0.1)], E, 330, { alpha: 0.2, sparks: 2 });
  for (let l = 0; l < 26; l++) {
    const y = -0.9 + l * 0.03;
    const w = 0.62;
    pen.line(
      [
        [-w + l * 0.004, y],
        [w + l * 0.004, y],
      ],
      0.8,
      0.35 + 0.6 * pen.noise(l * 0.6, 1),
      0.6,
    );
  }
  for (let i = 0; i < 420; i++) {
    const x = (pen.random() - 0.5) * 1.2;
    const y = -0.9 + Math.floor(pen.random() * 26) * 0.03;
    pen.square(x, y, 0.8 + pen.random(), 0.9, pen.random());
  }
  E.forEach((e) => hub(pen, e[0], e[1] - 0.02, 0.07, 3));
};

const trident: Motif = (pen) => {
  threads(pen, () => [-1.9, pen.gaussian(0.5)], [[-0.35, 0, 0.02]], 130, { alpha: 0.2 });
  threads(
    pen,
    () => [-0.35, pen.gaussian(0.03)],
    [
      [1.1, -0.85, 0.11],
      [1.1, 0, 0.11],
      [1.1, 0.85, 0.11],
    ],
    300,
    { alpha: 0.24 },
  );
  hub(pen, -0.35, 0, 0.2, 7);
  [-0.85, 0, 0.85].forEach((y) => {
    for (let r = 0; r < 9; r++)
      for (let c = 0; c < 9; c++) pen.square(1.1 + c * 0.05, y - 0.2 + r * 0.05, 1.1, 0.4 + pen.random() * 0.6, 0.3 + 0.7 * pen.random());
  });
};

const comb: Motif = (pen) => {
  threads(pen, () => [-1.9, pen.gaussian(0.06)], [[-0.5, 0, 0.02]], 90, { alpha: 0.3, sparks: 5 });
  threads(
    pen,
    () => [-0.5, pen.gaussian(0.03)],
    Array.from({ length: 9 }, (_, i) => [1.5, -1.3 + i * 0.325, 0.03]),
    330,
    { alpha: 0.22 },
  );
  hub(pen, -0.5, 0, 0.14);
  for (let i = 0; i < 9; i++) hub(pen, 1, -0.98 + i * 0.245, 0.035, 2);
};

const gate: Motif = (pen) => {
  for (let i = 0; i < 26; i++) {
    const s = 0.3 + i * 0.05;
    for (const d of [-1, 1])
      pen.line(
        [
          [d * (s * 0.62), -s * 1.05],
          [d * (s * 1.25), 0],
          [d * (s * 0.62), s * 1.05],
        ],
        1,
        0.35 + 0.6 * pen.noise(i * 0.5, d + 2),
        0.5 * (1.1 - i / 30),
      );
  }
  threads(pen, (i) => [-1.9, pen.gaussian(0.35)], [[1.9, 0, 0.35]], 150, { alpha: 0.16, sparks: 4 });
  for (let i = 0; i < 300; i++) pen.dot((pen.random() - 0.5) * 3.6, pen.gaussian(0.05), 0.6 + pen.random() * 1.8, 1, pen.random());
};

const branches: Motif = (pen) => {
  const go = (x: number, y: number, a: number, d: number, w: number) => {
    if (d === 0) {
      hub(pen, x, y, 0.03, 2);
      return;
    }
    const l = 0.15 + pen.random() * 0.18;
    const X = x + Math.cos(a) * l;
    const Y = y + Math.sin(a) * l;
    for (let i = 0; i < w; i++)
      pen.curve(
        [x + i * 0.008, y],
        [x + Math.cos(a) * l * 0.5 + i * 0.008, y],
        [X - Math.cos(a) * l * 0.3 + i * 0.008, Y],
        [X + i * 0.008, Y],
        0.9,
        0.45 + 0.5 * pen.random(),
        0.6,
      );
    pen.dot(x, y, 1.5, 0.95, 0.9);
    go(X, Y, a + pen.gaussian(0.26), d - 1, Math.max(1, w - 1));
    if (pen.random() < 0.62) go(X, Y, a + (pen.random() < 0.5 ? -1 : 1) * (0.5 + pen.random() * 0.5), d - 1, Math.max(1, w - 2));
  };
  for (let i = 0; i < 7; i++) go(-0.2 + pen.gaussian(0.1), 1.35, -1.57 + (i - 3) * 0.2, 9, 6);
  closedCurves(pen, 18, (o, q) => 0.2 + 2.1 * q, 0.5, 0.1, -0.2, 1.35);
};

const cable: Motif = (pen) => {
  for (let i = 0; i < 120; i++) {
    const ph = (i / 120) * TAU;
    const rr = 0.3 + 0.05 * ((i * 7) % 5);
    const P = [];
    for (let s = 0; s <= 170; s++) {
      const x = -2 + s * 0.0236;
      const q = Math.exp(-x * x * 0.55);
      P.push([x, Math.sin(ph + x * 2.1) * (rr + 0.7 * (1 - q)) + x * -0.12, Math.cos(ph + x * 2.1)]);
    }
    for (let s = 0; s < 170; s += 6) {
      const d = (P[s][2] + 1) / 2;
      pen.line(
        P.slice(s, s + 7).map((p) => [p[0], p[1]]),
        0.6 + 0.9 * d,
        0.25 + 0.7 * d * pen.noise(i * 0.3, s * 0.05),
        0.08 + 0.6 * d * d,
      );
    }
  }
  for (let i = 0; i < 420; i++) {
    const x = (pen.random() - 0.5) * 3.8;
    const q = Math.exp(-x * x * 0.55);
    pen.dot(x, pen.gaussian(0.16 + 0.5 * (1 - q)) + x * -0.12, 0.5 + pen.random() * 1.8, 1, pen.random());
  }
};

const slit: Motif = (pen) => {
  for (let j = 0; j < 70; j++) {
    const y = -1.7 + j * 0.05;
    if (Math.abs(y) < 0.12) continue;
    for (let c = 0; c < 5; c++)
      pen.line(
        [
          [-0.12 + c * 0.05, y],
          [-0.12 + c * 0.05, y + 0.036],
        ],
        1.5,
        0.3 + 0.6 * pen.noise(j * 0.4, c),
        0.3 + 0.5 * pen.noise(j * 0.3, c * 3),
      );
  }
  threads(pen, (i) => [-1.9, -0.9 + ((i * 0.618) % 1) * 1.8], [[0, 0, 0.03]], 190, { alpha: 0.2 });
  for (let i = 0; i < 170; i++) {
    const y = -1.2 + ((i * 0.618) % 1) * 2.4;
    pen.curve([0, pen.gaussian(0.02)], [0.5, 0], [0.7, y], [1.9, y], 0.7, 0.4 + 0.5 * pen.random(), 0.24);
  }
};

const loom: Motif = (pen) => {
  for (let i = 0; i < 280; i++) {
    const up = i % 2;
    const a = -1.35 + Math.floor(pen.random() * 9) * 0.34;
    const b = -1.35 + Math.floor(pen.random() * 9) * 0.34;
    const y = up ? -1.35 : 1.35;
    pen.curve([a + pen.gaussian(0.02), y], [a, y * 0.2], [b, y * 0.1], [b + pen.gaussian(0.1), 0], 0.7, 0.35 + 0.55 * pen.random(), 0.22);
  }
  for (let j = 0; j < 16; j++)
    pen.line(
      [
        [-1.9, -0.06 + j * 0.008],
        [1.9, -0.06 + j * 0.008],
      ],
      0.7,
      0.6 + 0.4 * pen.random(),
      0.5,
    );
  for (let i = 0; i < 260; i++) pen.dot((pen.random() - 0.5) * 3.4, pen.gaussian(0.04), 0.6 + pen.random() * 1.8, 1, pen.random());
  for (let i = 0; i < 9; i++) for (const y of [-1.2, 1.2]) hub(pen, -1.35 + i * 0.34, y, 0.07, 3);
};

const conveyor: Motif = (pen) => {
  const C = pen.camera(0.72, -0.5);
  for (let j = 0; j < 17; j++) {
    const z = -1.15 + j * 0.145;
    const P = [C(-2.4, 0.3, z), C(2.2, 0.3, z)];
    pen.line(P, 0.5, 0.4, 0.3);
    let x = -2.4;
    while (x < 2) {
      const l = 0.05 + pen.random() * 0.05;
      const m = pen.noise(x * 1.3 + 5, j * 0.4);
      if (pen.random() < 0.35 + m * 0.6) {
        const a = C(x, 0.3, z - 0.045);
        const b = C(x + l * 1.7, 0.3, z - 0.045);
        const c = C(x + l * 1.7, 0.3, z + 0.045);
        const d = C(x, 0.3, z + 0.045);
        const e = C(x, 0.22, z - 0.045);
        const f = C(x + l * 1.7, 0.22, z - 0.045);
        const g = C(x, 0.22, z + 0.045);
        const h2 = C(x + l * 1.7, 0.22, z + 0.045);
        pen.line([e, f, h2, g], 0.8, 0.55 + 0.45 * m, 0.6 + 0.4 * m, true);
        pen.line([g, d, c, h2], 0.8, 0.5 + 0.5 * m, 0.6 * m + 0.3);
      }
      x += l * 1.7 + 0.05;
    }
  }
};

const relay: Motif = (pen) => {
  brokenContours(pen, 16, { x: -0.5, radius: 0.62, wobble: 0.3, gaps: 0.12, stretch: 1.1, roughness: 2 });
  threads(
    pen,
    () => [-0.05 + pen.gaussian(0.02), pen.gaussian(0.14)],
    [
      [1.15, -0.95, 0.05],
      [1.15, -0.32, 0.05],
      [1.15, 0.32, 0.05],
      [1.15, 0.95, 0.05],
    ],
    240,
    { alpha: 0.24 },
  );
  [-0.95, -0.32, 0.32, 0.95].forEach((y) => hub(pen, 1.15, y, 0.14, 6));
};

const uplift: Motif = (pen) => {
  for (let i = 0; i < 210; i++) {
    const x = -1.5 + ((i * 0.618) % 1) * 3;
    const t = x * 0.16;
    pen.curve([x, 1.9], [x, 0.7], [t, 0.5], [t + pen.gaussian(0.02), -0.35], 0.7, 0.35 + 0.5 * pen.random(), 0.24);
    for (let d = 0; d < 2; d++) {
      const p = pen.pointOnCurve([x, 1.9], [x, 0.7], [t, 0.5], [t, -0.35], pen.random());
      pen.square(...p, 0.7 + pen.random() * 1.4, 1, pen.random());
    }
  }
  const C = pen.camera(0, -0.55);
  for (let p = 0; p < 12; p++) dottedRing(pen, C, -0.4 - p * 0.07, 0.62 + p * 0.03, 120, 0.9, 0.9 - p * 0.05, 1.1);
};

const layers: Motif = (pen) => {
  const L = [1, 3, 5, 4, 6, 3, 1];
  const pos = L.map((n, i) => Array.from({ length: n }, (_, j) => [(j - (n - 1) / 2) * 0.42, -1.35 + i * 0.45]));
  for (let l = 0; l < L.length - 1; l++)
    for (const a of pos[l])
      for (const b of pos[l + 1]) {
        if (pen.random() < 0.3 && L[l] > 1 && L[l + 1] > 1) continue;
        for (let m = 0; m < 9; m++)
          pen.curve(
            [a[0] + pen.gaussian(0.02), a[1]],
            [a[0], a[1] + 0.24],
            [b[0], b[1] - 0.24],
            [b[0] + pen.gaussian(0.02), b[1]],
            0.6,
            0.35 + 0.5 * pen.random(),
            0.2,
          );
      }
  pos.flat().forEach(([x, y], i) => {
    hub(pen, x, y, 0.075, 4);
    if (i % 4 === 0) hub(pen, x, y, 0.12, 7);
  });
};

const streams: Motif = (pen) => {
  for (let i = 0; i < 150; i++) {
    const b = (i / 149) * 2 - 1;
    const m = Math.pow(pen.noise(i * 0.21, 3), 1.6) * 1.5;
    const P = [];
    for (let s = 0; s <= 160; s++) {
      const x = -2 + s * 0.026;
      const q = 0.24 + 0.76 * Math.pow(Math.abs(Math.sin(x * 0.95 + 0.5)), 1.4);
      P.push([x, b * 1.15 * q + 0.34 * Math.sin(x * 1.7) + 0.05 * Math.sin(x * 6 + i * 0.35) * q]);
    }
    pen.line(P, 0.7 + m * 0.5, 0.35 + 0.5 * m, 0.14 + 0.3 * m);
    for (let d = 0; d < 5; d++) {
      const s = Math.floor(pen.random() * 150);
      const l = 2 + Math.floor(pen.random() * 7);
      pen.line(P.slice(s, s + l), 1.5 + pen.random() * 1.3, 0.95, 0.35 + 0.65 * pen.random());
    }
  }
};

export const FLOWS_MOTIFS = { cascade, trident, comb, gate, branches, cable, slit, loom, conveyor, relay, uplift, layers, streams };
