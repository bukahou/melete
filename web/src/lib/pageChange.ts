/** 页内跳转开始了；detail 是要去的地址。 */
export const PAGE_CHANGE_STARTS = "melete:page-change-starts";

/** 这次跳转会不会换一页：只差锚点的当场就到，没有可等的。 */
export function leavesPage(to: string, from: string): boolean {
  const [next, now] = [new URL(to, from), new URL(from)];
  return next.pathname !== now.pathname || next.search !== now.search;
}
