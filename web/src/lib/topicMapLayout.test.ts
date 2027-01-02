import { describe, expect, it } from "vitest";
import { dotPitch } from "./dotMatrix";
import { FITS, TILE_HEAD, layoutTopicMap } from "./topicMapLayout";

// 一个大题库的形状：大类有大有小，最大的考点是最小的几十倍
const LARGE = [
  [490, 281, 63, 50], [163, 139, 130, 83, 81, 56, 51, 39, 31, 29, 19, 16, 34], [433, 93, 79, 54, 48, 33, 22],
  [211, 117, 99, 66, 42, 26], [141, 101, 44, 43, 29, 23, 23, 23, 20, 20, 19, 16, 48], [110, 77, 69, 66, 40, 25, 39],
  [87, 70, 67, 16], [64, 47, 47, 29, 19, 30], [66, 64, 42], [54, 46, 27, 23], [24, 15], [23, 12, 32],
].map((topics) => ({ topics: topics.map((questionCount) => ({ questionCount })) }));
const SMALL = [[18, 6, 4, 4, 3, 3, 3, 2, 2], [10, 7, 6, 5, 4, 2], [6, 6, 5, 3]].map((t) => ({ topics: t.map((questionCount) => ({ questionCount })) }));

describe("知识地图的摆法", () => {
  for (const [name, groups] of Object.entries({ 大题库: LARGE, 小题库: SMALL })) {
    for (const fit of FITS) {
      it(`${name} · ${fit.name}：每格都点得准，不出界、不重叠`, () => {
        const { height, groups: placed } = layoutTopicMap(groups, fit);
        const tiles = placed.flatMap((g) => g.tiles);
        expect(tiles).toHaveLength(groups.flatMap((g) => g.topics).length);
        for (const t of tiles) {
          expect(t.w, JSON.stringify(t)).toBeGreaterThanOrEqual(fit.minWidth);
          expect(t.h, JSON.stringify(t)).toBeGreaterThanOrEqual(fit.minHeight);
          expect(t.x).toBeGreaterThanOrEqual(-1e-6);
          expect(t.x + t.w).toBeLessThanOrEqual(fit.width + 1e-6);
          expect(t.y + t.h).toBeLessThanOrEqual(height + 1e-6);
        }
        for (let i = 0; i < tiles.length; i++) for (let j = i + 1; j < tiles.length; j++) {
          const [a, b] = [tiles[i], tiles[j]];
          const apart = a.x + a.w <= b.x + 1e-6 || b.x + b.w <= a.x + 1e-6 || a.y + a.h <= b.y + 1e-6 || b.y + b.h <= a.y + 1e-6;
          expect(apart, `${i} 与 ${j}`).toBe(true);
        }
      });
    }
  }

  it("每格里都放得下自己那么多点，隔得开，看得清实心还是空心", () => {
    for (const fit of FITS) {
      const counts = LARGE.flatMap((g) => g.topics.map((t) => t.questionCount));
      const tiles = layoutTopicMap(LARGE, fit).groups.flatMap((g) => g.tiles);
      tiles.forEach((t, i) => expect(dotPitch(t.w, t.h - TILE_HEAD, counts[i]), `${fit.name} ${counts[i]}`).toBeGreaterThanOrEqual(4.5));
    }
  });

  it("大类的名字在自己那些格子的正上方，⛔ 不压在格子上", () => {
    for (const fit of FITS) {
      for (const g of layoutTopicMap(LARGE, fit).groups) {
        for (const t of g.tiles) {
          expect(t.y).toBeGreaterThanOrEqual(g.label.y + g.label.h - 1e-6);
          expect(t.x).toBeGreaterThanOrEqual(g.label.x - 1e-6);
          expect(t.x + t.w).toBeLessThanOrEqual(g.label.x + g.label.w + 1e-6);
        }
      }
    }
  });

  it("窄屏按大类一段一段往下排，次序与给进来的一致", () => {
    const { groups } = layoutTopicMap(LARGE, FITS[0]);
    for (let i = 1; i < groups.length; i++) {
      const above = Math.max(...groups[i - 1].tiles.map((t) => t.y + t.h));
      expect(groups[i].label.y).toBeGreaterThanOrEqual(above);
      expect(groups[i].label.x).toBe(0);
    }
  });

  it("同一类里题多的格子更大", () => {
    for (const fit of FITS) {
      const tiles = layoutTopicMap(LARGE, fit).groups[1].tiles;
      expect(tiles[0].w * tiles[0].h).toBeGreaterThan(tiles[5].w * tiles[5].h);
    }
  });

  it("没有大类的题库不留名字的位置", () => {
    const { groups } = layoutTopicMap([{ topics: SMALL[0].topics }], FITS[2], { labelled: false });
    expect(Math.min(...groups[0].tiles.map((t) => t.y))).toBe(0);
  });
});
