import { watchDark } from "./theme";

/** 改窗口大小时尺寸一直在变，停下来这么久才重画。 */
const RESIZE_SETTLE_MS = 160;
/** 离画面还有这么远就先画好。 */
const PAINT_AHEAD = "300px";

/**
 * 画布该画的时候叫一声：滚到跟前、改了大小、换了深浅。看不见时不叫，滚出去时叫 onLeave。
 * 返回值停掉所有监听。该不该真的重画由 paint 自己判断。
 */
export function whileVisible(element: HTMLElement, paint: () => void, onLeave?: () => void): () => void {
  let visible = false;
  let settling: ReturnType<typeof setTimeout> | undefined;
  const paintIfVisible = () => { if (visible) paint(); };

  const seen = new IntersectionObserver((entries) => {
    visible = entries.at(-1)?.isIntersecting ?? false;
    if (visible) paint();
    else onLeave?.();
  }, { rootMargin: PAINT_AHEAD });
  const resized = new ResizeObserver(() => {
    clearTimeout(settling);
    settling = setTimeout(paintIfVisible, RESIZE_SETTLE_MS);
  });
  seen.observe(element);
  resized.observe(element);
  const stopWatchingTheme = watchDark(paintIfVisible);

  return () => {
    seen.disconnect();
    resized.disconnect();
    stopWatchingTheme();
    clearTimeout(settling);
  };
}
