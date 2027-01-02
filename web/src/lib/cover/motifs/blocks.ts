import { TAU, type Motif } from "../pen";
import { isometricCity } from "../shapes";

// 画法：一格格的方块。名字说的是画出来的样子，与任何题库无关

const blocks: Motif = (pen) =>
  isometricCity(pen, {
    cells: 9,
    gap: 0.34,
    height: (x, z, i, j) => 0.08 + 0.1 * pen.noise(i, j) + (pen.random() > 0.72 ? 0.18 + 0.62 * pen.random() : 0),
    lit: 0.55,
    pitch: -0.58,
    base: 0.62,
  });

const fort: Motif = (pen) =>
  isometricCity(pen, {
    cells: 13,
    gap: 0.24,
    height: (x, z, i, j) => (i % 4 === 3 || (j % 4 === 3 && j < 12) ? 0 : 0.1 + 0.36 * pen.noise(i * 0.7, j * 0.7 + 3)),
    lit: 0.6,
    fence: true,
    size: 1.72,
    pitch: -0.72,
  });

const ramp: Motif = (pen) =>
  isometricCity(pen, {
    cells: 9,
    gap: 0.4,
    height: (x, z, i, j) => 0.04 + Math.pow((x + 1) / 2, 2.4) * 1.15 * (0.8 + 0.35 * pen.noise(i, j)),
    lit: 0.55,
    yaw: 0.95,
    pitch: -0.5,
    base: 0.6,
    size: 2.2,
  });

const pillars: Motif = (pen) =>
  isometricCity(pen, {
    cells: 7,
    gap: 0.66,
    height: (x, z, i, j) => 0.12 + 1.15 * Math.pow(pen.noise(i * 0.9 + 3, j * 0.8), 1.5),
    lit: 0.8,
    yaw: 0.7,
    pitch: -0.46,
    base: 0.66,
    size: 2.3,
  });

const beacon: Motif = (pen) => {
  isometricCity(pen, {
    cells: 13,
    gap: 0.3,
    height: (x, z, i, j) => (i === 6 && j === 6 ? 1.45 : 0.04 + 0.1 * pen.noise(i, j)),
    lit: 0.5,
    base: 0.72,
    size: 2.3,
  });
  for (let i = 0; i < 70; i++) {
    const a = -0.5 + (i / 69) * 0.32;
    pen.line(
      [
        [0, -0.66],
        [Math.cos(a) * 2.4, -0.66 + Math.sin(a) * 2.4],
      ],
      0.6,
      0.7,
      0.16 * (1 - Math.abs(i - 35) / 40),
    );
    pen.line(
      [
        [0, -0.66],
        [-Math.cos(a) * 2.4, -0.66 + Math.sin(a) * 2.4],
      ],
      0.6,
      0.7,
      0.16 * (1 - Math.abs(i - 35) / 40),
    );
  }
};

const steps: Motif = (pen) =>
  isometricCity(pen, { cells: 6, gap: 0.14, height: (x, z, i, j) => 0.16 * (1 + ((i * 3 + j * 5) % 4)), lit: 0.5, pitch: -0.62, size: 1.95, base: 0.6 });

const stacks: Motif = (pen) =>
  isometricCity(pen, {
    cells: 7,
    gap: 0.18,
    height: (x, z, i, j) => 0.13 * (1 + Math.floor(Math.pow(pen.noise(i * 0.9 + 1, j * 0.9), 1.6) * 6)),
    lit: 0.6,
    yaw: 0.5,
    pitch: -0.58,
    size: 2.15,
    base: 0.6,
  });

const floaters: Motif = (pen) =>
  isometricCity(pen, { cells: 7, gap: 0.5, height: () => 0.24, lift: (i, j) => 0.15 + 0.95 * pen.noise(i * 0.8 + 2, j * 0.8 + 6), lit: 0.6 });

const mound: Motif = (pen) =>
  isometricCity(pen, {
    cells: 11,
    gap: 0.36,
    height: (x, z, i, j) => Math.max(0.04, 1.3 * Math.exp(-4.2 * (x * x + z * z)) * (0.7 + 0.6 * pen.noise(i, j))),
    lit: 0.55,
    base: 0.66,
    size: 2.3,
  });

export const BLOCKS_MOTIFS = { blocks, fort, ramp, pillars, beacon, steps, stacks, floaters, mound };
