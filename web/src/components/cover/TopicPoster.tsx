import type { CSSProperties } from "react";
import type { TopicCover } from "@/lib/claims";
import { hasWideLetters, longestPart } from "@/lib/labelWidth";
import { CoverArt } from "./CoverArt";

/**
 * 竖的海报：封面上压着考点的名字。宽度由外面定，高是宽的一倍半。
 * lang 是名字的语言（题库的语言，不一定是界面的）。
 */
export function TopicPoster({ name, lang, cover, badge }: { name: string; lang: string; cover?: TopicCover; badge?: React.ReactNode }) {
  return (
    <span className="poster">
      <CoverArt cover={cover} framing="poster" />
      <b className={`poster-name display ${hasWideLetters(name) ? "wide" : ""}`} lang={lang} style={{ "--name-size": nameSize(name) } as CSSProperties}>{name}</b>
      {badge && <span className="poster-badge num">{badge}</span>}
    </span>
  );
}

/** 名字多大（占海报宽的百分之几）：最长的那一截要在一行里放得下。 */
export const nameSize = (name: string) => Math.round(Math.min(15.5, 148 / longestPart(name)) * 10) / 10;
