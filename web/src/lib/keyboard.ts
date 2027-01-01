/** 焦点在能打字的地方：这时候按的字母是内容，⛔ 不当快捷键抢走。 */
export function isTyping(target: EventTarget | null): boolean {
  return target instanceof HTMLElement && (target.isContentEditable || target.matches("input, select, textarea"));
}
