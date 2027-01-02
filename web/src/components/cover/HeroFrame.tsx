import type { TopicCover } from "@/lib/claims";
import { displayWidth, hasWideLetters } from "@/lib/labelWidth";
import { CoverArt } from "./CoverArt";

/** 大图上写的东西，都已经是能直接显示的样子。 */
export type HeroWords = {
  cover?: TopicCover;
  title: string;
  /** 名字的语言 */
  lang: string;
  facts: React.ReactNode[];
  /** 一句说明 */
  summary?: string;
};

/**
 * 一个考点的大图：封面铺满，左下是它的名字、做到哪了、一句说明、按钮。首页与考点页共用。
 * 手机上整张封面摆在正中，背后是它自己糊开的颜色。
 */
export function HeroFrame({ cover, eyebrow, title, lang, facts, summary, actions, children }: HeroWords & { eyebrow?: React.ReactNode; actions: React.ReactNode; children?: React.ReactNode }) {
  return (
    <section className="hero">
      <div className="hero-scene"><CoverArt cover={cover} framing="scene" /></div>
      <div className="hero-body">
        <span className="poster hero-poster"><CoverArt cover={cover} framing="poster" /></span>
        {eyebrow && <p className="eyebrow">{eyebrow}</p>}
        <h1 className={`display hero-title ${titleClass(title)}`} lang={lang}>{title}</h1>
        <p className="hero-facts num">{facts.map((fact, i) => <span key={i}>{fact}</span>)}</p>
        {summary && <p className="hero-summary">{summary}</p>}
        <div className="hero-actions">{actions}</div>
      </div>
      {children}
    </section>
  );
}

/** 名字短就写得很大；长的收小，免得折成三四行把按钮顶下去。 */
const titleClass = (title: string) => {
  const width = displayWidth(title);
  return `${width <= 9 ? "" : width <= 18 ? "long" : "longest"} ${hasWideLetters(title) ? "wide" : ""}`;
};
