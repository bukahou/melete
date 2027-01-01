import type { Activity, ActivityBucket } from "./claims";

/** 一格：那一天（周、月）的次数与正确率。没有作答时没有正确率，⛔ 不当成 0。 */
export type ChartPoint = { bucket: ActivityBucket; height: number; y?: number };
/** 连得起来的一段折线。中间有一格没有作答就断开，⛔ 不连成一条假线。 */
export type ChartRun = { from: number; ys: number[] };
export type ActivityChartData = {
  points: ChartPoint[];
  runs: ChartRun[];
  most: number;
  /** 正确率图的下沿（百分比）；上沿总是 100 */
  floor: number;
  safetyY?: number;
};

/** 正确率图的下沿在最低的那一格下面再留这么多，落到整十上。 */
const FLOOR_ROOM = 5;
const FLOOR_MAX = 50;

/** 位置都换成 0–100：柱子的高度从下往上，正确率的 y 从上往下。 */
export function activityChart(activity: Activity, safetyRate?: number): ActivityChartData {
  const { buckets } = activity;
  const most = Math.max(0, ...buckets.map((b) => b.attemptCount));
  const rates = buckets.map((b) => b.rate).filter((r): r is number => r != null);
  const lowest = Math.min(FLOOR_MAX, ...rates, safetyRate ?? 100);
  const floor = Math.max(0, Math.floor((lowest - FLOOR_ROOM) / 10) * 10);
  const yOf = (rate: number) => ((100 - rate) / (100 - floor)) * 100;

  const points = buckets.map((bucket) => ({
    bucket, height: most > 0 ? (bucket.attemptCount / most) * 100 : 0, y: bucket.rate == null ? undefined : yOf(bucket.rate),
  }));
  const runs: ChartRun[] = [];
  points.forEach(({ y }, i) => {
    if (y == null) return;
    if (i > 0 && points[i - 1].y != null) runs.at(-1)!.ys.push(y);
    else runs.push({ from: i, ys: [y] });
  });
  return { points, runs, most, floor, safetyY: safetyRate == null ? undefined : yOf(safetyRate) };
}
