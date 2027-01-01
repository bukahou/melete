/** 焦点在能打字的地方：这时候按的字母是内容，⛔ 不当快捷键抢走。 */
export function isTyping(target: EventTarget | null): boolean {
  return target instanceof HTMLElement && (target.isContentEditable || target.matches("input, select, textarea"));
}

/** 用语集那一页的大检索框。按 / 时有它就到它那里，没有才到侧栏的。 */
export const TERM_QUERY_ID = "term-query";
