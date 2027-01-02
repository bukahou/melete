import { PAGE_CHANGE_STARTS } from "@/lib/pageChange";

/** Next 在页内跳转开始时叫它；告诉画进度线的组件。 */
export function onRouterTransitionStart(url: string) {
  window.dispatchEvent(new CustomEvent(PAGE_CHANGE_STARTS, { detail: url }));
}
