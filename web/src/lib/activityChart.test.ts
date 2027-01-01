import { describe, expect, it } from "vitest";
import { activityChart } from "./activityChart";
import type { Activity } from "./claims";

const activity = (...cells: ([number, number] | 0)[]): Activity => ({
  range: "30d", bucket: "day", timezone: "UTC", total: { attemptCount: 0, correctCount: 0, wrongCount: 0 },
  buckets: cells.map((c, i) => ({
    date: `2026-01-0${i + 1}`, endDate: `2026-01-0${i + 1}`, correctCount: 0, wrongCount: 0,
    attemptCount: c === 0 ? 0 : c[0], ...(c === 0 ? {} : { rate: c[1] }),
  })),
});

describe("学习履历的两张图", () => {
  it("没有作答的那天正确率断开：⛔ 不连过去，⛔ 不画成 0", () => {
    const { runs, points } = activityChart(activity([10, 60], [5, 80], 0, [2, 100], 0, 0, [1, 70], [1, 70]));
    expect(runs.map((r) => [r.from, r.ys.length])).toEqual([[0, 2], [3, 1], [6, 2]]);
    expect(points[2]).toMatchObject({ height: 0, y: undefined });
  });
  it("柱子按最多的那天等比", () => {
    const { points, most } = activityChart(activity([10, 60], [5, 80], 0));
    expect(most).toBe(10);
    expect(points.map((p) => p.height)).toEqual([100, 50, 0]);
  });
  it("最低的那天也画在图里：全错的是 0%，落在最下面", () => {
    const low = activityChart(activity([1, 0], [4, 100]), 82);
    expect(low.floor).toBe(0);
    expect(low.points.map((p) => p.y)).toEqual([100, 0]);
    const usual = activityChart(activity([10, 62], [10, 90]), 82);
    expect(usual.floor).toBe(40);
    expect(usual.safetyY).toBeCloseTo(30);
  });
  it("没有安全线就不画；一次都没有也不出错", () => {
    expect(activityChart(activity([1, 50])).safetyY).toBeUndefined();
    expect(activityChart(activity(0, 0))).toMatchObject({ most: 0, runs: [] });
  });
});
