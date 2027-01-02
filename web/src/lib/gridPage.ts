/** 数字格一段这么多题，题多的集合分几段看。也是题目列表接口一页的上限。 */
export const GRID_PAGE = 100;

/** 分段：第 1 到 100 题、101 到 200…… page 从 0 数；一段就放得下时没有。 */
export const gridPages = (total: number) =>
  total <= GRID_PAGE ? [] : Array.from({ length: Math.ceil(total / GRID_PAGE) }, (_, i) => ({ page: i, from: i * GRID_PAGE + 1, to: Math.min(total, (i + 1) * GRID_PAGE) }));

/**
 * 看第几段（从 0 数）：地址写了就照它（p 从 1 数，越界的收到头尾），没写就是要接着做的那道题在的那一段。
 */
export function gridPageOf(p: string | string[] | undefined, total: number, current = 0): number {
  const last = Math.max(0, Math.ceil(total / GRID_PAGE) - 1);
  const wanted = typeof p === "string" && /^\d+$/.test(p) ? Number(p) - 1 : Math.floor(current / GRID_PAGE);
  return Math.min(last, Math.max(0, wanted));
}
