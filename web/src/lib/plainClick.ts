import type { MouseEvent } from "react";

/** 普通的左键点击在本页处理；带着 Ctrl、Shift、中键的让浏览器照常开新标签页。 */
export const plainClick = (act: () => void) => (e: MouseEvent) => {
  if (e.button !== 0 || e.ctrlKey || e.metaKey || e.shiftKey || e.altKey) return;
  e.preventDefault();
  act();
};
