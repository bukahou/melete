import type { CSSProperties } from "react";
import Link from "next/link";
import type { TopicMap as TopicMapData, TopicMapTopic } from "@/lib/claims";
import { setHref } from "@/lib/drillSpec";
import { emWidth, twoLineWidth } from "@/lib/labelWidth";
import { FITS, layoutTopicMap, type PlacedMap } from "@/lib/topicMapLayout";
import type { Box } from "@/lib/treemap";
import type { HomeT } from "./Headline";
import { MapTip } from "./MapTip";

/**
 * 知识地图：一格一个考点，越大题越多，越深越拿稳。点一格去练那个考点。
 *
 * 分组、次序、档位、哪些并成一格都是接口定的，这里只管摆（lib/topicMapLayout）。
 * 全部位置在服务端算好写进样式，浏览器里没有脚本参与排版。
 */
export function TopicMap({ t, slug, map }: { t: HomeT; slug: string; map: TopicMapData }) {
  const labelled = map.groups.some((g) => g.name);
  const fits = FITS.map((fit) => ({ fit, placed: layoutTopicMap(map.groups, fit, { labelled }) }));
  const at = (box: (m: PlacedMap) => Box) =>
    Object.fromEntries(fits.map(({ fit, placed }) => [`--${fit.name}`, inset(box(placed), fit.width, placed.height)])) as CSSProperties;
  const heights = Object.fromEntries(fits.map(({ fit, placed }) => [`--height-${fit.name}`, `${Math.round(placed.height)}px`])) as CSSProperties;

  // 名次只在「凭错题挑出来」时标：按题数挑的那三块，格子大小已经说明了
  const ranks = new Map(map.weakest.basis === "mistakes" ? map.weakest.topics.map((x, i) => [x.tagIds.join(), i + 1]) : []);

  return (
    <div className="topic-map" data-topic-map>
      <div className="map-area" style={heights}>
        {map.groups.map((g, gi) => (
          <div key={gi} role="group" aria-label={g.name}>
            {g.name && <div className="map-group" style={at((m) => m.groups[gi].label)} aria-hidden>{g.name}</div>}
            {g.topics.map((topic, ti) => (
              <Tile key={ti} t={t} topic={topic} rank={ranks.get(topic.tagIds.join())}
                    href={setHref(slug, { mode: "domain", tagIds: topic.tagIds }, "home")}
                    position={at((m) => m.groups[gi].tiles[ti])} />
            ))}
          </div>
        ))}
      </div>
      <MapTip />
    </div>
  );
}

/** 横向写成百分比（跟着地图伸缩），纵向写成像素（高度是定死的）。 */
function inset(b: Box, width: number, height: number): string {
  const pct = (v: number) => `${Math.round((v / width) * 10000) / 100}%`;
  return `${Math.round(b.y)}px ${pct(width - b.x - b.w)} ${Math.round(height - b.y - b.h)}px ${pct(b.x)}`;
}

/** 没有这种写法：多宽的格子都放不下。 */
const NEVER = 999;

function Tile({ t, topic, rank, href, position }: {
  t: HomeT; topic: TopicMapTopic; rank?: number; href: string; position: CSSProperties;
}) {
  const { name, shortName, questionCount: count, seenCount: seen, wrongCount: wrong, level } = topic;
  const detail = seen > 0 ? t("tipSeen", { count, seen, wrong }) : t("tipUnseen", { count });
  const ems = { "--full": emWidth(name), "--short": shortName ? emWidth(shortName) : NEVER, "--wrap": twoLineWidth(name) ?? NEVER };
  return (
    // ⛔ 不预取：几十格同时在屏幕上，预取就是几十个请求
    <Link href={href} prefetch={false} className={`map-tile level-${level}`} style={{ ...position, ...ems } as CSSProperties}
          aria-label={`${name}${t("comma")}${detail}${rank ? `${t("comma")}${t("rank", { rank })}` : ""}`} data-tip={`${name}\n${detail}`}>
      <span className="map-name">{name}</span>
      {shortName && <span className="map-short">{shortName}</span>}
      <span className="map-wrap">{name}</span>
      <span className="map-count">{t("questions", { n: count })}</span>
      {rank && <span className="rank">{rank}</span>}
    </Link>
  );
}

/** 颜色的意思。 */
export function MapLegend({ t }: { t: HomeT }) {
  return (
    <div className="map-legend" role="img" aria-label={t("legend")}>
      <i className="level-0" />{t("legendUnseen")}
      <span className="w-2" />{t("legendWeak")}
      {[1, 2, 3, 4, 5].map((l) => <i key={l} className={`level-${l}`} />)}{t("legendStrong")}
    </div>
  );
}
