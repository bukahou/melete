import { describe, expect, it } from "vitest";
import { dotCenters, widestPitch } from "./dotMatrix";

describe("一个点一道题", () => {
  it("点数就是题数，都在格子里，互不重叠", () => {
    for (const [width, height, count] of [[160, 220, 433], [60, 40, 23], [44, 30, 3], [320, 50, 100]]) {
      const { pitch, centers } = dotCenters(width, height, count);
      expect(centers).toHaveLength(count);
      expect(new Set(centers.map(String)).size).toBe(count);
      for (const [x, y] of centers) {
        expect(x + pitch / 2).toBeLessThanOrEqual(width + 1e-6);
        expect(y + pitch / 2).toBeLessThanOrEqual(height + 1e-6);
      }
    }
  });

  it("题少的格子点不会摊得很开", () => {
    expect(dotCenters(300, 300, 2, 14).pitch).toBe(14);
    expect(dotCenters(300, 300, 2).pitch).toBeLessThanOrEqual(11);
  });

  it("题少的图点大一些，题多的图不会比平常疏", () => {
    expect(widestPitch(1100 * 360, 90)).toBeGreaterThan(widestPitch(1100 * 600, 3000));
    expect(widestPitch(1100 * 600, 3000)).toBe(11);
    expect(widestPitch(1100 * 600, 0)).toBe(22);
  });

  it("第一个点在左上，先往右排", () => {
    const { centers } = dotCenters(40, 40, 5);
    expect(centers[1][0]).toBeGreaterThan(centers[0][0]);
    expect(centers[1][1]).toBe(centers[0][1]);
    expect(centers.at(-1)![1]).toBeGreaterThan(centers[0][1]);
  });

  it("没有题、格子太小时什么都不画", () => {
    expect(dotCenters(50, 50, 0).centers).toEqual([]);
    expect(dotCenters(3, 3, 400).centers).toEqual([]);
  });
});
