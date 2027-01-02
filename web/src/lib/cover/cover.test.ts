import { readFileSync, readdirSync } from "node:fs";
import { describe, expect, it } from "vitest";
import { recordingCanvas } from "@/testing/recordingCanvas";
import { hasMotif } from "./motifs";
import { paintCover, type CoverSpec, type Framing } from "./paintCover";

const SHARED = new URL("../../../../pipeline/banks/_shared/", import.meta.url);

/** 题库配置里用到的全部画法。 */
function configuredMotifs(): string[] {
  type Entry = string | { same_as?: string; motif?: string };
  const files = readdirSync(SHARED).filter((f) => f.endsWith("-topic-covers.json"));
  const entries = files.flatMap((f) => {
    const { groups } = JSON.parse(readFileSync(new URL(f, SHARED), "utf8")) as { groups: { topics: Record<string, Entry> }[] };
    return groups.flatMap((g) => Object.values(g.topics));
  });
  return [...new Set(entries.map((e) => (typeof e === "string" ? e : e.motif)).filter((m) => m != null))];
}

const draw = (spec: CoverSpec, framing: Framing = "poster", light = true, size: [number, number] = [200, 300]) => {
  const { ctx, strokes, scratch } = recordingCanvas(...size);
  paintCover(ctx, spec, framing, light, scratch);
  return strokes;
};

describe("考点封面", () => {
  const motifs = configuredMotifs();

  it("题库配置里用到的画法，网页都会画", () => {
    expect(motifs.length).toBeGreaterThan(30);
    expect(motifs.filter((m) => !hasMotif(m))).toEqual([]);
  });

  it("每种画法都真的画了东西，没有画歪到数不成数", () => {
    for (const motif of motifs) {
      const strokes = draw({ motif, hue: 150, seed: 11 });
      expect(strokes.length, motif).toBeGreaterThan(300);
      expect(strokes.find((s) => /NaN|undefined|Infinity/.test(s)), motif).toBeUndefined();
    }
  });

  it("同样的画法、色相、种子，画出来一样；换了种子就不一样", () => {
    for (const motif of motifs) {
      const first = draw({ motif, hue: 48, seed: 123 }, "wide", false, [320, 180]);
      expect(draw({ motif, hue: 48, seed: 123 }, "wide", false, [320, 180]), motif).toEqual(first);
      expect(draw({ motif, hue: 48, seed: 124 }, "wide", false, [320, 180]), motif).not.toEqual(first);
    }
  });

  it("没见过的画法用通用的那一种：照样有画，不报错，也跟着种子变", () => {
    const unknown = draw({ motif: "还没有的画法", hue: 200, seed: 5 });
    expect(unknown.length).toBeGreaterThan(300);
    expect(unknown).toEqual(draw({ motif: "", hue: 200, seed: 5 }));
    expect(unknown).not.toEqual(draw({ motif: "", hue: 200, seed: 6 }));
    // 对象自带的名字也不是画法
    expect(draw({ motif: "constructor", hue: 200, seed: 5 })).toEqual(unknown);
  });

  it("整屏头图不铺底色，别的取景都先铺满", () => {
    const spec = { motif: motifs[0], hue: 90, seed: 3 };
    const ground = "fillStyle(oklch(.975 .008 90))";
    expect(draw(spec, "scene")).not.toContain(ground);
    for (const framing of ["poster", "wide", "square"] as const) expect(draw(spec, framing), framing).toContain(ground);
  });
});
