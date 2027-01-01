/**
 * 一段字有多宽，单位是字号（em）：在服务端就要知道一个名字放不放得下一格，那里量不了真的字。
 *
 * 按字形的宽窄分几档，是拿界面上的窄体（globals.css 的 --font-num，500 字重）量出来的，每档取偏宽的值；
 * 中日文一个字算 1。宁可估宽一点：估窄了名字会被切掉一截，估宽了只是早一点换成短名。
 */
const GLYPHS: ReadonlyArray<[RegExp, number]> = [
  [/[^\u0000-\u024f]/, 1],
  [/[ijlI',.:;!|\s]/, 0.26],
  [/[frt1()[\]"*/-]/, 0.38],
  [/[mW%@]/, 0.76],
  [/[wM&]/, 0.66],
  [/[a-z0-9]/, 0.5],
];
const OTHER = 0.56; // 大写字母一类

export function emWidth(text: string): number {
  let em = 0;
  for (const ch of text) em += GLYPHS.find(([kind]) => kind.test(ch))?.[1] ?? OTHER;
  return Math.round(em * 100) / 100;
}

/**
 * 折成两行时，长的那一行有多宽；折不了就没有。
 * 有空格的在空格处折，挑两行最匀的一处；中日文哪里都能折，多算一个字 —— 浏览器会挑词与词之间折，两行不会正好各一半。
 */
export function twoLineWidth(text: string): number | undefined {
  const words = text.split(" ");
  if (words.length > 1) {
    return Math.min(...words.slice(1).map((_, i) =>
      Math.max(emWidth(words.slice(0, i + 1).join(" ")), emWidth(words.slice(i + 1).join(" ")))));
  }
  const full = emWidth(text);
  return full === text.length && full > 4 ? Math.ceil(full / 2) + 1 : undefined;
}
