import type { CSSProperties } from "react";
import type { TopicCover } from "@/lib/claims";
import { CoverArt } from "./CoverArt";

/**
 * 竖的海报：封面上压着考点的名字。宽度由外面定，高是宽的一倍半。
 * lang 是名字的语言（题库的语言，不一定是界面的）。
 */
export function TopicPoster({ name, lang, cover, badge }: { name: string; lang: string; cover?: TopicCover; badge?: React.ReactNode }) {
  return (
    <span className="poster">
      <CoverArt cover={cover} framing="poster" />
      <b className="poster-name display" lang={lang} style={{ "--name-size": nameSize(name) } as CSSProperties}>{name}</b>
      {badge && <span className="poster-badge num">{badge}</span>}
    </span>
  );
}

/** 名字多大（占海报宽的百分之几）：最长的那个词要在一行里放得下。中日文一个字算两格，而且哪里都能断行。 */
export function nameSize(name: string): number {
  const longestWord = Math.max(...name.split(/[\s]|(?<=[-/・、])/).map(wordWidth));
  return Math.round(Math.min(15.5, 148 / longestWord) * 10) / 10;
}

const WIDE_LETTER = /[⺀-鿿가-힯！-｠]/u;
/** 一行最多放几个全角字：再长就让它折行 */
const WIDE_LETTERS_PER_LINE = 6;

function wordWidth(word: string): number {
  const letters = [...word];
  const wide = letters.filter((c) => WIDE_LETTER.test(c)).length;
  return Math.min(wide, WIDE_LETTERS_PER_LINE) * 2 + (letters.length - wide);
}
