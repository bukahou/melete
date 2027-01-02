import type { CSSProperties } from "react";
import Link from "next/link";
import type { TopicMap as TopicMapData, TopicMapTopic } from "@/lib/claims";
import { PLAIN_COVER } from "@/lib/cover/paintCover";
import { topicHref } from "@/lib/drillSpec";
import { FITS, layoutTopicMap, type PlacedMap } from "@/lib/topicMapLayout";
import type { Box } from "@/lib/treemap";
import { MapDots } from "./MapDots";
import { nameLang, type HomeT } from "./text";

/**
 * 知识地图：一格一个考点，一个点一道题。点一格去那个考点。
 *
 * 分组、次序、每道题上次对还是错、哪些并成一格都是接口定的，这里只管摆（lib/topicMapLayout）。
 * 格子的位置在服务端算好写进样式，没有脚本也在、也点得到；点由 MapDots 画上去。
 */
export function TopicMap({ t, slug, map, locale, bankLocale }: { t: HomeT; slug: string; map: TopicMapData; locale: string; bankLocale: string }) {
  const labelled = map.groups.some((g) => g.name);
  const fits = FITS.map((fit) => ({ fit, placed: layoutTopicMap(map.groups, fit, { labelled }) }));
  const at = (box: (m: PlacedMap) => Box) =>
    Object.fromEntries(fits.map(({ fit, placed }) => [`--${fit.name}`, inset(box(placed), fit.width, placed.height)])) as CSSProperties;
  const heights = Object.fromEntries(fits.map(({ fit, placed }) => [`--height-${fit.name}`, `${Math.round(placed.height)}px`])) as CSSProperties;

  return (
    <section className="home-section">
      <div className="section-head">
        <h2>{t("map")}</h2><small>{t("mapNote")}</small>
        <div className="section-side map-legend"><i className="right" />{t("legendRight")}<i className="wrong" />{t("legendWrong")}<i />{t("legendUnseen")}</div>
      </div>
      {/* 地图有几十个链接：用键盘的人可以一步跳过去 */}
      <a href="#after-map" className="sr-only focus:not-sr-only focus:mb-2 focus:inline-block">{t("skipMap")}</a>
      <div className="topic-map">
        <div className="map-area" style={heights}>
          <MapDots />
          {map.groups.map((g, gi) => (
            <div key={gi} role="group" aria-label={g.name}>
              {g.name && <div className="map-group" style={at((m) => m.groups[gi].label)} aria-hidden>{g.name}</div>}
              {g.topics.map((topic, ti) => (
                <Tile key={ti} t={t} topic={topic} href={topicHref(slug, topic.tagIds, "home")} lang={nameLang(topic.localized, locale, bankLocale)}
                      position={{ ...at((m) => m.groups[gi].tiles[ti]), "--hue": topic.cover?.hue ?? PLAIN_COVER.hue } as CSSProperties} />
              ))}
            </div>
          ))}
        </div>
      </div>
      <span id="after-map" tabIndex={-1} />
    </section>
  );
}

/** 横向写成百分比（跟着地图伸缩），纵向写成像素（高度是定死的）。 */
function inset(b: Box, width: number, height: number): string {
  const pct = (v: number) => `${Math.round((v / width) * 10000) / 100}%`;
  return `${Math.round(b.y)}px ${pct(width - b.x - b.w)} ${Math.round(height - b.y - b.h)}px ${pct(b.x)}`;
}

function Tile({ t, topic, href, lang, position }: { t: HomeT; topic: TopicMapTopic; href: string; lang: string; position: CSSProperties }) {
  const { name, shortName, questionCount: count, seenCount: seen, wrongCount: wrong, rate, marks } = topic;
  const detail = seen > 0 && rate != null ? t("tipSeen", { rate, count, seen, wrong }) : t("tipUnseen", { count });
  const spoken = `${name}${t("comma")}${detail}`;
  return (
    // ⛔ 不预取：几十格同时在屏幕上，预取就是几十个请求
    <Link href={href} prefetch={false} className="map-tile" style={position} aria-label={spoken} title={spoken} data-marks={marks}>
      <span className="map-head"><b lang={lang}>{shortName ?? name}</b>{rate != null && seen > 0 && <small className="num">{rate}%</small>}</span>
    </Link>
  );
}
