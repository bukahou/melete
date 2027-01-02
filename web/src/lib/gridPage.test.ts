import { describe, expect, it } from "vitest";
import { gridPageOf, gridPages } from "./gridPage";

describe("数字格分段", () => {
  it("一百题以内不分段", () => {
    expect(gridPages(100)).toEqual([]);
  });
  it("最后一段到最后一题为止", () => {
    expect(gridPages(137)).toEqual([{ page: 0, from: 1, to: 100 }, { page: 1, from: 101, to: 137 }]);
    expect(gridPages(200)).toHaveLength(2);
  });
  it("没写第几段：到要接着做的那道题在的那一段", () => {
    expect(gridPageOf(undefined, 250, 99)).toBe(0);
    expect(gridPageOf(undefined, 250, 100)).toBe(1);
    expect(gridPageOf(undefined, 250)).toBe(0);
  });
  it("写了就照它；越界的收到头尾，不是数字的当没写", () => {
    expect(gridPageOf("1", 250, 240)).toBe(0);
    expect(gridPageOf("9", 250)).toBe(2);
    expect(gridPageOf("0", 250, 240)).toBe(0);
    for (const bad of ["", "-1", "1e9", ["2"]]) expect(gridPageOf(bad, 250, 240)).toBe(2);
  });
});
