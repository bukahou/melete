import { TAU, type Motif } from "../pen";
import { hub, closedCurves, brokenContours, dottedGlobe } from "../shapes";

// 画法：一圈圈的线与点。名字说的是画出来的样子，与任何题库无关

const fingerprint: Motif = (pen) => {
  brokenContours(pen, 30, { radius: 1.34, wobble: 0.62, gaps: 0.13, stretch: 1.22, roughness: 1.15, y: 0.05 });
};

const rosette: Motif = (pen) => {
  closedCurves(pen, 56, (o, q) => 0.62 + 0.34 * Math.sin(o * 9 + q * TAU) + 0.14 * Math.sin(o * 18 - q * TAU * 2), 0.7, 0.34);
  closedCurves(pen, 30, (o, q) => 0.2 + 0.1 * Math.sin(o * 6 + q * TAU), 0.7, 0.5);
  closedCurves(pen, 26, (o, q) => 1.3 + 0.12 * Math.sin(o * 24 + q * TAU), 0.6, 0.3);
};

const knot: Motif = (pen) => {
  for (let i = 0; i < 34; i++) {
    const P = [];
    const ph = 0.5 + (i / 34) * 0.5;
    for (let s = 0; s <= 420; s++) {
      const o = (s / 420) * TAU;
      P.push([Math.sin(o * 3 + ph) * 0.84, Math.sin(o * 4 + ph * 0.4) * 1.02]);
    }
    pen.line(P, 0.8, 0.3 + (0.65 * i) / 34, 0.14 + (0.34 * i) / 34);
  }
  closedCurves(pen, 14, (o, q) => 0.1 + 0.22 * q, 0.9, 0.7);
};

const seal: Motif = (pen) => {
  closedCurves(pen, 48, (o, q) => 0.95 + 0.16 * Math.sin(o * 16 + q * TAU) + 0.05 * Math.sin(o * 48), 0.7, 0.3);
  closedCurves(pen, 40, (o, q) => 0.34 + 0.3 * Math.sin(o * 5 + q * TAU), 0.7, 0.32);
  closedCurves(pen, 5, (o, q) => 1.25 + 0.05 * q, 1, 0.6);
};

const overlap: Motif = (pen) => {
  const U3 = [
    [-0.56, 0.34],
    [0.56, 0.34],
    [0, -0.52],
  ];
  for (const [x, y] of U3)
    for (let r = 1; r < 34; r++) {
      const q = r / 34;
      const P = [];
      for (let s = 0; s <= 140; s++) {
        const o = (s / 140) * TAU;
        P.push([x + Math.cos(o) * q * 1.3, y + Math.sin(o) * q * 1.3]);
      }
      pen.line(P, 0.9, 0.85 - q * 0.5, 0.75 * Math.pow(1 - q, 1.5) + 0.05);
    }
  for (let i = 0; i < 700; i++) {
    const a = pen.random() * TAU;
    const r = 0.1 + pen.gaussian(0.42);
    const x = Math.cos(a) * r;
    const y = -0.02 + Math.sin(a) * r;
    pen.dot(x, y, 0.5 + pen.random() * 1.5, 1, 0.25 + 0.6 * pen.random());
  }
  U3.forEach(([x, y]) => hub(pen, x, y, 0.12, 5));
};

const wheel: Motif = (pen) => {
  closedCurves(pen, 30, (o, q) => 0.56 + 0.34 * q, 0.7, 0.4);
  for (let i = 0; i < 7; i++)
    for (let m = 0; m < 15; m++) {
      const a = (i / 7) * TAU - 1.57 + (m - 7) * 0.009;
      pen.line(
        [
          [Math.cos(a) * 0.16, Math.sin(a) * 0.16],
          [Math.cos(a) * 1.28, Math.sin(a) * 1.28],
        ],
        0.7,
        0.5 + 0.45 * pen.random(),
        0.42,
      );
    }
  for (let i = 0; i < 7; i++) {
    const a = (i / 7) * TAU - 1.57;
    hub(pen, Math.cos(a) * 1.32, Math.sin(a) * 1.32, 0.1, 5);
  }
  closedCurves(pen, 9, (o, q) => 0.05 + 0.15 * q, 0.8, 0.6);
  for (let i = 0; i < 420; i++) {
    const a = pen.random() * TAU;
    const r = 0.56 + pen.random() * 0.34;
    pen.dot(Math.cos(a) * r, Math.sin(a) * r, 0.6 + pen.random() * 1.5, 1, pen.random());
  }
};

const radar: Motif = (pen) => {
  for (let r = 1; r < 30; r++)
    for (let i = 0; i < r * 9; i++) {
      const a = (i / (r * 9)) * TAU;
      const q = r * 0.052;
      const sw = ((a + 0.9) % TAU) / TAU;
      const m = Math.pow(sw, 3.2);
      pen.dot(Math.cos(a) * q, Math.sin(a) * q, 0.6 + m * 1.2, 0.3 + 0.65 * m, 0.16 + 0.84 * m);
    }
  closedCurves(pen, 7, (o, q) => 0.2 + 1.3 * q, 0.7, 0.5);
  pen.line(
    [
      [0, 0],
      [Math.cos(-0.9) * 1.56, Math.sin(-0.9) * 1.56],
    ],
    1.6,
    1,
    1,
  );
  [
    [0.5, -0.7],
    [-0.45, -0.62],
    [0.2, -1.05],
  ].forEach(([x, y]) => hub(pen, x, y, 0.08, 4));
};

const dials: Motif = (pen) => {
  for (const [x, y, s] of [
    [-0.32, -0.3, 0.95],
    [0.78, 0.66, 0.55],
    [0.78, -0.98, 0.36],
  ])
    for (let r = 0; r < 7; r++) {
      const R0 = s * (0.25 + r * 0.125);
      const n = Math.round(30 + r * 26);
      const L = s * 0.05;
      for (let i = 0; i < n; i++) {
        const a = (i / n) * TAU;
        const b = i % 5 === 0;
        pen.line(
          [
            [x + Math.cos(a) * R0, y + Math.sin(a) * R0],
            [x + Math.cos(a) * (R0 + L * (b ? 1.9 : 1)), y + Math.sin(a) * (R0 + L * (b ? 1.9 : 1))],
          ],
          b ? 1.3 : 0.8,
          b ? 0.9 : 0.5,
          (((a / TAU) * 3 + r * 0.37) % 1) * 0.8 + 0.15,
        );
      }
    }
};

const globe: Motif = (pen) => dottedGlobe(pen, 1.02, 46);

const orbits: Motif = (pen) => {
  dottedGlobe(pen, 0.72, 26, { rise: 1.3 });
  for (let r = 0; r < 9; r++)
    for (const t of [-0.5, 0.5]) {
      const P = [];
      for (let s = 0; s <= 120; s++) {
        const o = (s / 120) * TAU;
        const x = Math.cos(o) * (1.18 + r * 0.03);
        const y = Math.sin(o) * (0.34 + r * 0.012);
        P.push([x * Math.cos(t) - y * Math.sin(t), x * Math.sin(t) + y * Math.cos(t)]);
      }
      pen.line(P, 0.7, 0.6, 0.34);
    }
};

const chords: Motif = (pen) => {
  const n = 16;
  const pt = (i: number, r: number) => [Math.cos((i / n) * TAU - 0.2) * r, Math.sin((i / n) * TAU - 0.2) * r];
  for (let i = 0; i < n; i++)
    for (let j = i + 1; j < n; j++)
      for (let m = 0; m < 3; m++) {
        const a = pt(i + pen.gaussian(0.1), 1.12);
        const b = pt(j + pen.gaussian(0.1), 1.12);
        pen.curve(a, [a[0] * 0.16, a[1] * 0.16], [b[0] * 0.16, b[1] * 0.16], b, 0.7, 0.35 + 0.55 * pen.random(), 0.15);
      }
  for (let i = 0; i < n; i++) {
    const [x, y] = pt(i, 1.16);
    hub(pen, x, y, 0.07, 3);
    for (let m = 0; m < 16; m++) {
      const a = (i / n) * TAU - 0.2 + pen.gaussian(0.09);
      pen.line(
        [
          [Math.cos(a) * 1.24, Math.sin(a) * 1.24],
          [Math.cos(a) * (1.3 + pen.random() * 0.5), Math.sin(a) * (1.3 + pen.random() * 0.5)],
        ],
        0.7,
        0.6,
        0.4,
      );
    }
  }
  hub(pen, 0, 0, 0.13);
};

const radialTree: Motif = (pen) => {
  const lv = [
    [1, 0],
    [7, 0.42],
    [28, 0.86],
    [112, 1.32],
  ];
  for (let l = 1; l < 4; l++) {
    const [n, r] = lv[l];
    const [pn, pr] = lv[l - 1];
    for (let i = 0; i < n; i++) {
      const a = (i / n) * TAU;
      const p = (Math.floor(i / (n / pn)) / pn) * TAU + (l > 1 ? ((n / pn - 1) / 2 / n) * TAU : 0);
      const A = [Math.cos(p) * pr, Math.sin(p) * pr];
      const B = [Math.cos(a) * r, Math.sin(a) * r];
      const m = (pr + r) / 2;
      for (let q = 0; q < (l === 1 ? 9 : l === 2 ? 4 : 1); q++)
        pen.curve(
          [A[0] + pen.gaussian(0.008), A[1] + pen.gaussian(0.008)],
          [Math.cos(p) * m, Math.sin(p) * m],
          [Math.cos(a) * m, Math.sin(a) * m],
          B,
          0.8,
          0.5 + 0.4 * pen.random(),
          0.5,
        );
      if (l < 3) {
        hub(pen, B[0], B[1], l === 1 ? 0.07 : 0.034, 3);
      } else {
        pen.dot(B[0], B[1], 1.7, 0.95, 0.9);
      }
    }
  }
  hub(pen, 0, 0, 0.13, 6);
  closedCurves(pen, 3, (o, q) => 1.42 + 0.2 * q, 0.5, 0.3);
};

const burst: Motif = (pen) => {
  for (let i = 0; i < 330; i++) {
    const a = (i / 330) * TAU;
    const r = 0.2 + 1.6 * Math.pow(pen.noise(i * 0.09, 1), 0.6) + pen.random() * 0.3;
    pen.line(
      [
        [Math.cos(a) * 0.16, Math.sin(a) * 0.16],
        [Math.cos(a) * r, Math.sin(a) * r],
      ],
      0.6,
      0.4 + 0.4 * pen.random(),
      0.24,
    );
    pen.dot(Math.cos(a) * r, Math.sin(a) * r, 0.9 + pen.random() * 1.6, 0.95, 0.8);
  }
  closedCurves(pen, 9, (o, q) => 0.3 + 1.4 * q, 0.9, 0.3);
  hub(pen, 0, 0, 0.15, 6);
};

const sunburst: Motif = (pen) => {
  for (let i = 0; i < 150; i++) {
    const a = (i / 150) * TAU - 1.57;
    const m = pen.noise(i * 0.16, 3);
    const r = 0.42 + 1.02 * m;
    for (let s = 0; s < Math.floor((r - 0.42) / 0.034); s++)
      pen.square(Math.cos(a) * (0.46 + s * 0.034), Math.sin(a) * (0.46 + s * 0.034), 0.7 + s * 0.045, 0.35 + s * 0.024, 0.35 + 0.65 * (s * 0.034));
  }
  closedCurves(pen, 10, (o, q) => 0.12 + 0.24 * q, 0.8, 0.5);
  closedCurves(pen, 4, (o, q) => 0.7 + 0.9 * q, 0.5, 0.25);
};

const swirl: Motif = (pen) => {
  for (let a = 0; a < 5; a++)
    for (let i = 0; i < 520; i++) {
      const q = i / 520;
      const r = 0.1 + 1.5 * Math.pow(q, 0.8);
      const o = q * TAU * 1.5 + (a / 5) * TAU + pen.gaussian(0.05);
      const m = pen.noise(i * 0.05, a * 4);
      pen.dot(Math.cos(o) * r, Math.sin(o) * r * 0.94, 0.6 + 1.7 * m * (0.3 + q), 0.35 + 0.65 * m, 0.25 + 0.75 * m);
    }
  closedCurves(pen, 26, (o, q) => 0.12 + 1.5 * q, 0.5, 0.16);
};

export const RINGS_MOTIFS = {
  fingerprint,
  rosette,
  knot,
  seal,
  overlap,
  wheel,
  radar,
  dials,
  globe,
  orbits,
  chords,
  "radial-tree": radialTree,
  burst,
  sunburst,
  swirl,
};
