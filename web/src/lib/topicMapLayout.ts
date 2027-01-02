import { dotPitch } from "./dotMatrix";
import { squarify, type Box } from "./treemap";

/**
 * 知识地图的格子怎么摆：按大类分块，块里按考点切。
 *
 * 只算位置：题数、次序、哪些并成一格都是接口给的。摆法在服务端算好几套（FITS），一起写进页面，
 * 由 CSS 按地图实际的宽度挑一套（styles/home.css 的容器查询）——
 * ⛔ 不等浏览器量了宽度再摆：那样首屏会先空着、或先画错再跳一下。
 * 横向的位置写成百分比，所以同一套里窗口变宽变窄，格子跟着伸缩；跨过界线就换一套。
 */
export type Fit = {
  name: "narrow" | "medium" | "wide";
  /** 按多宽来摆（px）。真正的宽度在这附近，两边差得不多，格子才不会被拉扁 */
  width: number;
  /** 起始高度（px）；narrow 每个大类各算各的，这里是每段最少多高 */
  height: number;
  /** 一格至少多宽、多高（px）：要写得下名字、点得准。达不到就把地图加高 */
  minWidth: number;
  minHeight: number;
};

/** ⚠️ 各套的使用范围在 styles/home.css 的容器查询里（560、900），两边一起改。 */
export const FITS: readonly [Fit, Fit, Fit] = [
  { name: "narrow", width: 354, height: 56, minWidth: 44, minHeight: 36 },
  { name: "medium", width: 740, height: 260, minWidth: 44, minHeight: 34 },
  { name: "wide", width: 1120, height: 260, minWidth: 44, minHeight: 34 },
];

/** 一格里至少隔这么开，点才分得清是实心还是空心。 */
const MIN_PITCH = 4.5;
/** 题再少的格子也按全图的这么一份算，不然写不下名字；大类同理。 */
const TILE_FLOOR = 0.019;
const GROUP_FLOOR = 0.05;
const LABEL = 24;       // 大类名字那一条的高度
export const TILE_HEAD = 20; // 一格里写名字的那一条
const GROUP_GAP = 20;   // 块与块之间
const TILE_GAP = 12;    // 格与格之间
const SEGMENT_GAP = 18; // 窄屏，段与段之间

type Group = { topics: ReadonlyArray<{ questionCount: number }> };
export type PlacedGroup = { label: Box; tiles: Box[] };
export type PlacedMap = { height: number; groups: PlacedGroup[] };

const sum = (xs: readonly number[]) => xs.reduce((a, b) => a + b, 0);
/** 面积按题数，太小的补到能写下名字。 */
function weigh(groups: readonly Group[]): number[][] {
  const total = sum(groups.flatMap((g) => g.topics.map((t) => t.questionCount)));
  return groups.map((g) => g.topics.map((t) => Math.max(t.questionCount, total * TILE_FLOOR)));
}

export function layoutTopicMap(groups: readonly Group[], fit: Fit, { labelled = true } = {}): PlacedMap {
  const label = labelled ? LABEL : 0;
  return fit.name === "narrow" ? stacked(groups, fit, label) : mosaic(groups, fit, label);
}

/** 宽屏：大类也按大小切开，铺成一整张。 */
function mosaic(groups: readonly Group[], fit: Fit, label: number): PlacedMap {
  const weights = weigh(groups);
  const total = sum(weights.map(sum));
  const blocks = weights.map((w) => Math.max(sum(w), total * GROUP_FLOOR));
  return grownUntilReadable(fit, groups, (height) => ({
    height,
    groups: squarify(blocks, { x: 0, y: 0, w: fit.width + GROUP_GAP, h: height + GROUP_GAP }).map((b, i) => ({
      label: { x: b.x, y: b.y, w: b.w - GROUP_GAP, h: label },
      tiles: tilesIn(weights[i], { x: b.x, y: b.y + label, w: b.w - GROUP_GAP, h: b.h - GROUP_GAP - label }),
    })),
  }));
}

/** 窄屏：一个大类一段，自上而下；每段各自长到格子点得准为止。 */
function stacked(groups: readonly Group[], fit: Fit, label: number): PlacedMap {
  let y = 0;
  const weights = weigh(groups);
  const placed = groups.map((g, i) => {
    const one = grownUntilReadable(fit, [g], (height) => ({
      height,
      groups: [{ label: { x: 0, y, w: fit.width, h: label }, tiles: tilesIn(weights[i], { x: 0, y: y + label, w: fit.width, h: height }) }],
    }));
    y += label + one.height + SEGMENT_GAP;
    return one.groups[0];
  });
  return { height: Math.max(0, y - SEGMENT_GAP), groups: placed };
}

/** 切成格子，格与格之间留出缝。 */
function tilesIn(weights: number[], box: Box): Box[] {
  return squarify(weights, { ...box, w: box.w + TILE_GAP, h: box.h + TILE_GAP })
    .map((b) => ({ ...b, w: b.w - TILE_GAP, h: b.h - TILE_GAP }));
}

/** 从起始高度一点点加高，直到每一格都点得准、里面的点都分得清；加到 12 倍还不行就用其中最好的一次。 */
function grownUntilReadable(fit: Fit, groups: readonly Group[], place: (height: number) => PlacedMap): PlacedMap {
  const counts = groups.flatMap((g) => g.topics.map((t) => t.questionCount));
  let best: { map: PlacedMap; score: number } | undefined;
  for (let height = fit.height; height <= fit.height * 12; height *= 1.03) {
    const map = place(Math.round(height));
    const score = Math.min(...map.groups.flatMap((g) => g.tiles).map((t, i) =>
      Math.min(t.w / fit.minWidth, t.h / fit.minHeight, dotPitch(t.w, t.h - TILE_HEAD, counts[i]) / MIN_PITCH)));
    if (score >= 1) return map;
    if (!best || score > best.score) best = { map, score };
  }
  return best!.map;
}
