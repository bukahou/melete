import { describe, expect, it } from "vitest";
import { pickContextFromForm, pickQuery, rangeValue, selectionOf, selectionQuery } from "./pickForm";

// 考纲域那一组里可选的值：两个考纲域，和一个分组（它下面的考点是 11、12）
const TREE = ["1", "2", "11,12"];

describe("考点一组、考纲域一组", () => {
  const context = (topics: string[], domains: string[]) => pickContextFromForm(selectionQuery({ topics, domains }));
  it("两组都选了才取交集；只选一组就是那一组的并集", () => {
    expect(context(["7", "8"], ["1", "11,12"])).toMatchObject({ tagIds: [7, 8], withinTagIds: [1, 11, 12] });
    expect(context(["7"], [])).toEqual({ mode: "pick", status: "all", tagIds: [7] });
    expect(context([], ["1", "2"])).toEqual({ mode: "pick", status: "all", tagIds: [1, 2] });
  });
  it.each([[["7", "8"], ["1"]], [["7"], []], [[], ["2", "11,12"]], [[], []], [["7"], ["11,12"]]])("刷新、退回来选中的还是那几项：%j %j", (topics, domains) => {
    expect(selectionOf(context(topics, domains), TREE)).toEqual({ topics, domains });
  });
  it("以前存下的链接：考纲域写在 t 里，分组是逗号串", () => {
    expect(selectionOf(pickContextFromForm(new URLSearchParams("t=1&t=11,12")), TREE)).toEqual({ topics: [], domains: ["1", "11,12"] });
    expect(selectionOf(pickContextFromForm(new URLSearchParams("t=11")), TREE)).toEqual({ topics: ["11"], domains: [] });
  });
});

describe("范围", () => {
  it("一段题号、一套卷子，写出来再读回来一样", () => {
    for (const c of [{ session: "", noFrom: 101, noTo: 200 }, { session: "2026r08" }]) {
      expect(pickContextFromForm(pickQuery({ mode: "pick", ...c }))).toEqual({ mode: "pick", status: "all", ...c });
    }
    expect(rangeValue({})).toBe("");
  });
});
