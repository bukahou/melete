import type { Motif } from "../pen";
import { dottedRing } from "../shapes";

/** 通用画法：斜放的一圈圈点，高低随种子起伏。没有封面的考点、没见过的画法都用它。 */
export const plainRings: Motif = (pen) => {
  const camera = pen.camera(0.35, -0.7);
  for (let ring = 0; ring < 20; ring++) {
    const swell = pen.noise(ring * 0.45, 3);
    dottedRing(pen, camera, 0.5 - swell * 0.9, 0.12 + ring * 0.07, 24 + ring * 9, 0.4 + 0.6 * swell, 0.35 + 0.65 * swell, 1 + swell);
  }
};
