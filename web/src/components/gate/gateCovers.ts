import type { CoverSpec } from "@/lib/cover/paintCover";

/**
 * 登录页背后那面墙上的画：固定的几十张，画法与颜色写在这里。
 * 没登录的人看得到这一页，⛔ 不从接口取，也不带考点的名字。
 */
export const GATE_COVERS: readonly CoverSpec[] = [
  ["drums", 205], ["ripples", 232], ["honeycomb", 285], ["orbits", 152], ["fingerprint", 262], ["peaks", 42],
  ["cascade", 165], ["rosette", 318], ["bricks", 28], ["comb", 250], ["globe", 190], ["halftone", 345],
  ["archway", 75], ["knot", 272], ["floors", 220], ["radar", 140], ["sheets", 300], ["bridge", 20],
  ["lens", 240], ["steps", 55], ["curtain", 332], ["wheel", 180], ["slit", 265], ["dome", 100],
  ["overlap", 212], ["streams", 10], ["dials", 292], ["blocks", 158], ["snowflake", 228], ["loom", 48],
].map(([motif, hue], i) => ({ motif: motif as string, hue: hue as number, seed: i + 1 }));
