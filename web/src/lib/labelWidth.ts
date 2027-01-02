const WIDE_LETTER = /[\u2e80-\u9fff\uac00-\ud7af\uff01-\uff60]/u;

/** 一段字大约多宽，以一个英文字母为 1；中日文一个字算 2。拿来挑字号，不求准。 */
export function displayWidth(text: string): number {
  let width = 0;
  for (const letter of text) width += WIDE_LETTER.test(letter) ? 2 : 1;
  return width;
}

/** 有没有中日文：展示字体只有英文与数字，有中日文的标题要另一套行高与字距。 */
export const hasWideLetters = (text: string) => WIDE_LETTER.test(text);

/**
 * 最长的那一截有多宽，海报上的名字按它定大小。英文在空格与连字符处能折行；中日文哪里都能折，
 * 但片假名的词折断了难认，所以一个词算一截。太长的封顶，⛔ 不为一个长词把整个名字写得很小。
 */
export function longestPart(text: string): number {
  return Math.max(...text.split(/\s|(?<=[-/・、])|(?<=[ァ-ー])(?![ァ-ー])|(?<![ァ-ー])(?=[ァ-ー])/u).map((part) => {
    const width = displayWidth(part);
    return hasWideLetters(part) ? Math.min(width, /[ァ-ー]/u.test(part) ? 16 : 12) : width;
  }));
}
