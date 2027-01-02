"use client";

import Link from "next/link";
import { useState } from "react";
import { Play } from "lucide-react";
import { useTranslations } from "next-intl";
import { CoverArt } from "@/components/cover/CoverArt";
import { displayWidth, hasWideLetters } from "@/lib/labelWidth";
import type { HeroSlide } from "./heroSlides";

/**
 * 首页最上面的大图：一个考点的封面铺满，左下是它的名字、做到哪了、从哪开始。
 * 右下的小图换着看，⛔ 不自己轮播 —— 正要点的按钮会被换掉。
 */
export function Hero({ slides }: { slides: HeroSlide[] }) {
  const t = useTranslations("home");
  const [at, setAt] = useState(0);
  const slide = slides[Math.min(at, slides.length - 1)];
  return (
    <section className="hero">
      <div className="hero-scene"><CoverArt cover={slide.cover} framing="scene" /></div>
      <div className="hero-body">
        {/* 手机上整张封面摆在正中；电脑上它就是背后的大图 */}
        <span className="poster hero-poster"><CoverArt cover={slide.cover} framing="poster" /></span>
        <p className="eyebrow">{slide.resuming && <i aria-hidden />}{slide.eyebrow}</p>
        <h1 className={`display hero-title ${titleClass(slide.title)}`} lang={slide.lang}>{slide.title}</h1>
        <p className="hero-facts num">
          {slide.rate && <span>{t.rich("rate", { rate: slide.rate, b: (c) => <b>{c}</b> })}</span>}
          {slide.facts.map((fact) => <span key={fact}>{fact}</span>)}
        </p>
        <div className="hero-actions">
          <Link href={slide.action.href} className="btn"><Play size={15} fill="currentColor" strokeWidth={0} aria-hidden />{slide.action.label}</Link>
          {slide.topicHref && <Link href={slide.topicHref} className="btn-quiet">{t("viewTopic")}</Link>}
        </div>
      </div>
      {slides.length > 1 && (
        <div className="hero-thumbs" role="group" aria-label={t("switchTopic")}>
          {slides.map((s, i) => (
            <button key={i} type="button" aria-pressed={s === slide} onClick={() => setAt(i)}>
              <CoverArt cover={s.cover} framing="wide" /><span className="display" lang={s.lang}>{s.title}</span>
            </button>
          ))}
        </div>
      )}
    </section>
  );
}

/** 名字短就写得很大；长的收小，免得折成三四行把按钮顶下去。 */
const titleClass = (title: string) => {
  const width = displayWidth(title);
  return `${width <= 9 ? "" : width <= 18 ? "long" : "longest"} ${hasWideLetters(title) ? "wide" : ""}`;
};
