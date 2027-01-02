/** 横着滚的一排到头了没有。滚动位置可能是小数，差不到一个像素就算到头。 */
export function shelfEnds({ scrollLeft, clientWidth, scrollWidth }: { scrollLeft: number; clientWidth: number; scrollWidth: number }) {
  return { atStart: scrollLeft < 1, atEnd: scrollLeft + clientWidth > scrollWidth - 1 };
}
