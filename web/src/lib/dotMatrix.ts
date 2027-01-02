/**
 * 一格里一个点一道题：点与点隔多远、各在哪。
 *
 * 间隔按「全放得下」往小里取，所以题多的格子点密、题少的格子点疏；但有个上限，不然三道题也会摊满一格。
 */
const STEP = 0.1;

/** 整张图共用的间隔上限：几千题的图上点小而密，几十题的图上点大一些，不会空荡荡的。 */
export function widestPitch(area: number, count: number): number {
  return Math.round(Math.min(22, Math.max(11, Math.sqrt((area * 0.4) / Math.max(1, count)))));
}

const fits = (width: number, height: number, pitch: number) => Math.floor(width / pitch) * Math.floor(height / pitch);

/** 放得下 count 个点、又不超过 widest 的最大间隔；怎么都放不下时是 0。 */
export function dotPitch(width: number, height: number, count: number, widest = 11): number {
  for (let pitch = widest; pitch >= 1; pitch = Math.round((pitch - STEP) * 10) / 10) {
    if (fits(width, height, pitch) >= count) return pitch;
  }
  return 0;
}

/** 每个点的圆心，从左上往右、往下排。 */
export function dotCenters(width: number, height: number, count: number, widest?: number): { pitch: number; centers: [x: number, y: number][] } {
  const pitch = dotPitch(width, height, count, widest);
  if (pitch === 0) return { pitch, centers: [] };
  const perRow = Math.floor(width / pitch);
  const centers = Array.from({ length: count }, (_, i): [number, number] => [((i % perRow) + 0.5) * pitch, (Math.floor(i / perRow) + 0.5) * pitch]);
  return { pitch, centers };
}
