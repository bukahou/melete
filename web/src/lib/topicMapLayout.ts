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
  /** 一格的短边至少多长（px）：鼠标 24，手指 40。达不到就把地图加高 */
  minSide: number;
};

/** ⚠️ 各套的使用范围在 styles/home.css 的容器查询里（520、740），两边一起改。 */
export const FITS: readonly [Fit, Fit, Fit] = [
  { name: "narrow", width: 324, height: 64, minSide: 40 },
  { name: "medium", width: 620, height: 600, minSide: 24 },
  { name: "wide", width: 820, height: 570, minSide: 24 },
];

/** 面积按题数的这个次方算：照实按题数，最大的一格会占掉半张图，小的看不见。 */
const EXPONENT = 0.75;
/** 每个大类白给全图的这么一份：名字要占一条的高度，小的大类不补就只剩一条缝。 */
const GROUP_BONUS = 0.01;
const LABEL = 19;      // 大类名字那一条的高度
const GROUP_GAP = 5;   // 块与块之间
const TILE_GAP = 2;    // 格与格之间
const SEGMENT_GAP = 12; // 窄屏，段与段之间

type Group = { topics: ReadonlyArray<{ questionCount: number }> };
export type PlacedGroup = { label: Box; tiles: Box[] };
export type PlacedMap = { height: number; groups: PlacedGroup[] };

const weightsOf = (g: Group) => g.topics.map((t) => t.questionCount ** EXPONENT);
const sum = (xs: readonly number[]) => xs.reduce((a, b) => a + b, 0);

export function layoutTopicMap(groups: readonly Group[], fit: Fit, { labelled = true } = {}): PlacedMap {
  const label = labelled ? LABEL : 0;
  return fit.name === "narrow" ? stacked(groups, fit, label) : mosaic(groups, fit, label);
}

/** 宽屏：大类也按大小切开，铺成一整张。 */
function mosaic(groups: readonly Group[], fit: Fit, label: number): PlacedMap {
  const weights = groups.map(weightsOf);
  const total = sum(weights.map(sum));
  const blocks = weights.map((w) => sum(w) + total * GROUP_BONUS);
  return grownUntilReachable(fit.height, fit.minSide, (height) => ({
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
  const placed = groups.map((g) => {
    const weights = weightsOf(g);
    const one = grownUntilReachable(fit.height, fit.minSide, (height) => ({
      height,
      groups: [{ label: { x: 0, y, w: fit.width, h: label }, tiles: tilesIn(weights, { x: 0, y: y + label, w: fit.width, h: height }) }],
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

/** 从 start 起一点点加高，直到最窄的一格也有 minSide；加到 8 倍还不行就用其中最好的一次。 */
function grownUntilReachable(start: number, minSide: number, place: (height: number) => PlacedMap): PlacedMap {
  let best: { map: PlacedMap; side: number } | undefined;
  for (let height = start; height <= start * 8; height *= 1.03) {
    const map = place(Math.round(height));
    const side = Math.min(...map.groups.flatMap((g) => g.tiles.map((t) => Math.min(t.w, t.h))));
    if (side >= minSide) return map;
    if (!best || side > best.side) best = { map, side };
  }
  return best!.map;
}
