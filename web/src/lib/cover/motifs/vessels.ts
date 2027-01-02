import { TAU, type Motif } from "../pen";
import { dottedDrum, threads, hub } from "../shapes";

// 画法：圆筒、圆盘。名字说的是画出来的样子，与任何题库无关

const fountain: Motif = (pen) => {
  const C = pen.camera(0, -0.42);
  dottedDrum(pen, C, 0, 0.02, 0.66, 0.46, 0.82, 30, 1, 110);
  for (let i = 0; i < 1500; i++) {
    const q = Math.pow(pen.random(), 0.8);
    const y = -1.75 + q * 1.85;
    const s = 0.62 - 0.28 * q;
    const x = pen.gaussian(s * 0.62);
    pen.square(
      x,
      y + pen.gaussian(0.05),
      0.7 + pen.random() * pen.random() * 3.4,
      0.3 + pen.random() * 0.7,
      (0.2 + 0.8 * pen.random()) * (0.25 + 0.75 * q),
    );
  }
  for (let i = 0; i < 16; i++) {
    const x = pen.gaussian(0.36);
    const y = -1.45 + pen.random() * 1.3;
    const s = 0.03 + pen.random() * 0.075;
    const a = pen.random() * 3;
    const D = (u: number, v: number, z: number) => {
      const c = Math.cos(a);
      const e = Math.sin(a);
      const X = u * c - z * e;
      const Z = u * e + z * c;
      return [x + X * s, y + (v * 0.86 - Z * 0.5) * s];
    };
    const B = [
      [-1, -1],
      [1, -1],
      [1, 1],
      [-1, 1],
    ];
    pen.line(
      B.map(([u, z]) => D(u, -1, z)),
      0.9,
      0.95,
      0.95,
      true,
    );
    pen.line(
      B.map(([u, z]) => D(u, 1, z)),
      0.7,
      0.6,
      0.5,
      true,
    );
    B.forEach(([u, z]) => pen.line([D(u, -1, z), D(u, 1, z)], 0.8, 0.8, 0.7));
  }
};

const drums: Motif = (pen) => {
  const C = pen.camera(0, -0.4);
  dottedDrum(pen, C, -0.86, -0.5, 0.42, 0.42, 0.95, 20, 0.32, 70);
  dottedDrum(pen, C, 0.86, -0.5, 0.42, 0.42, 0.95, 20, 0.32, 70);
  dottedDrum(pen, C, 0, -0.72, 0.6, 0.6, 1.35, 34, 1, 110);
};

const platters: Motif = (pen) => {
  const C = pen.camera(0.3, -0.62);
  for (let p = 2; p >= 0; p--) {
    const y = -0.42 + p * 0.42;
    for (let r = 10; r < 62; r++) {
      const R0 = (r / 62) * 1.12;
      let a = pen.random();
      while (a < 1 + 0.0001) {
        const e = a + 0.02 + pen.random() * 0.16;
        const m = pen.noise(r * 0.3 + p * 9, a * 9);
        const P = [];
        for (let s = 0; s <= 10; s++) {
          const o = (a + ((e - a) * s) / 10) * TAU;
          P.push(C(Math.cos(o) * R0, y, Math.sin(o) * R0));
        }
        const d = P[5][2];
        pen.line(P, 0.9, 0.2 + 0.8 * m * d + 0.1, (0.12 + 0.9 * m * m) * (0.35 + 0.8 * d) * (1 - p * 0.24));
        a = e + 0.012;
        if (a > 1.9) break;
        if (a > 1 && r % 2) break;
      }
    }
    for (const q of [0.17, 1.13]) {
      const P = [];
      for (let s = 0; s <= 100; s++) P.push(C(Math.cos((s / 100) * TAU) * q, y, Math.sin((s / 100) * TAU) * q));
      pen.line(P, 1.3, 0.9, 0.85 - p * 0.2);
    }
  }
};

const bolts: Motif = (pen) => {
  const bolt = (x: number, y: number, X: number, Y: number, d: number, w: number) => {
    if (d === 0) {
      pen.line(
        [
          [x, y],
          [X, Y],
        ],
        w,
        0.95,
        0.9,
      );
      pen.line(
        [
          [x, y],
          [X, Y],
        ],
        w * 4,
        0.5,
        0.12,
      );
      return;
    }
    const mx = (x + X) / 2 + pen.gaussian(0.13) * Math.hypot(X - x, Y - y);
    const my = (y + Y) / 2 + pen.gaussian(0.07) * Math.hypot(X - x, Y - y);
    bolt(x, y, mx, my, d - 1, w);
    bolt(mx, my, X, Y, d - 1, w);
    if (pen.random() < 0.5 && d > 1) bolt(mx, my, mx + pen.gaussian(0.5), my + 0.2 + pen.random() * 0.5, d - 2, w * 0.45);
  };
  const C = pen.camera(0, -0.5);
  dottedDrum(pen, C, 0, 0.28, 0.95, 0.95, 0.5, 16, 0.7, 130);
  for (let i = 0; i < 5; i++) bolt(0.1 + pen.gaussian(0.1), -1.7, pen.gaussian(0.42), 0.3 + pen.gaussian(0.05), 6, i ? 1 : 2.2);
};

const funnel: Motif = (pen) => {
  threads(pen, (i) => [-1.9, -1.3 + ((i * 0.618) % 1) * 2.6], [[-0.05, 0, 0.03]], 220, { alpha: 0.2 });
  threads(pen, () => [-0.05, pen.gaussian(0.02)], [[0.55, 0, 0.08]], 60, { alpha: 0.3, sparks: 5 });
  hub(pen, -0.05, 0, 0.16);
  const C = pen.camera(0, -0.38);
  dottedDrum(pen, C, 0.98, -0.4, 0.4, 0.4, 0.84, 20, 0.9, 80);
};

const bridge: Motif = (pen) => {
  const C = pen.camera(0, -0.38);
  dottedDrum(pen, C, -0.98, -0.5, 0.5, 0.5, 1, 22, 0.5, 80);
  dottedDrum(pen, C, 0.98, -0.62, 0.52, 0.52, 1.24, 28, 1, 90);
  for (let i = 0; i < 120; i++) {
    const y = -0.45 + ((i * 0.618) % 1) * 0.95;
    pen.curve([-0.6, y], [0, y - 0.25], [0, y - 0.4], [0.6, y - 0.06], 0.7, 0.4 + 0.5 * pen.random(), 0.24);
    for (let d = 0; d < 3; d++) {
      const p = pen.pointOnCurve([-0.6, y], [0, y - 0.25], [0, y - 0.4], [0.6, y - 0.06], pen.random());
      pen.square(...p, 0.6 + pen.random() * 1.5, 1, pen.random());
    }
  }
};

const exchange: Motif = (pen) => {
  for (let i = 0; i < 76; i++) {
    const r = 0.62 + i * 0.0075;
    for (const s of [0, Math.PI]) {
      const Q: [number, number][] = [];
      for (let q = 0; q <= 60; q++) {
        const a = s + 0.25 + (q / 60) * 2.55;
        Q.push([Math.cos(a) * r * (1 + 0.08 * Math.sin(a * 3 + i * 0.2)), Math.sin(a) * r * 1.05]);
      }
      pen.line(Q, 0.7, 0.35 + 0.55 * pen.random(), 0.3);
      for (let d = 0; d < 3; d++) pen.dot(...Q[Math.floor(pen.random() * 60)], 0.7 + pen.random() * 1.8, 1, 0.8);
    }
  }
  const C = pen.camera(0, -0.4);
  dottedDrum(pen, C, 0, -0.3, 0.34, 0.34, 0.62, 18, 0.9, 64);
};

export const VESSELS_MOTIFS = { fountain, drums, platters, bolts, funnel, bridge, exchange };
