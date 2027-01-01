import { describe, expect, it } from "vitest";
import { squarify, type Box } from "./treemap";

const area = (b: Box) => b.w * b.h;

describe("矩形树图", () => {
  const box = { x: 10, y: 20, w: 300, h: 200 };
  const weights = [6, 1, 3, 2, 4, 2, 6, 1];
  const boxes = squarify(weights, box);

  it("面积之比 = 分量之比，次序与给进来的一致", () => {
    const unit = (300 * 200) / weights.reduce((a, b) => a + b, 0);
    weights.forEach((w, i) => expect(area(boxes[i])).toBeCloseTo(w * unit, 6));
  });

  it("铺满整个长方形：不出界、不重叠", () => {
    for (const b of boxes) {
      expect(b.x).toBeGreaterThanOrEqual(box.x - 1e-6);
      expect(b.y).toBeGreaterThanOrEqual(box.y - 1e-6);
      expect(b.x + b.w).toBeLessThanOrEqual(box.x + box.w + 1e-6);
      expect(b.y + b.h).toBeLessThanOrEqual(box.y + box.h + 1e-6);
    }
    for (let i = 0; i < boxes.length; i++) for (let j = i + 1; j < boxes.length; j++) {
      const [a, b] = [boxes[i], boxes[j]];
      const overlap = Math.max(0, Math.min(a.x + a.w, b.x + b.w) - Math.max(a.x, b.x)) * Math.max(0, Math.min(a.y + a.h, b.y + b.h) - Math.max(a.y, b.y));
      expect(overlap, `${i} 与 ${j}`).toBeLessThan(1e-6);
    }
  });

  it("切得比排成一条方正", () => {
    const worst = Math.max(...boxes.map((b) => Math.max(b.w / b.h, b.h / b.w)));
    expect(worst).toBeLessThan(3);
  });

  it("一格就是整个长方形；没有格子就什么都没有", () => {
    expect(squarify([5], box)).toEqual([box]);
    expect(squarify([], box)).toEqual([]);
  });
});
