import { describe, expect, it } from "vitest";
import { emWidth, twoLineWidth } from "./labelWidth";

describe("估一段字有多宽", () => {
  // 右边是在浏览器里用那个窄体量出来的
  const measured: Record<string, number> = {
    "Morning Gallery": 6.04, CloudBurst: 4.34, Organizations: 5.41, "Window Manager": 6.65, Scaling: 2.87, "Secret Mailbox": 5.72, EventPlanner: 5.22, "Data Warehouse 360": 8.02,
  };
  for (const [text, actual] of Object.entries(measured)) {
    it(`${text}：不少估（会被切掉），也不多估超过一成`, () => {
      expect(emWidth(text)).toBeGreaterThanOrEqual(actual);
      expect(emWidth(text)).toBeLessThan(actual * 1.1);
    });
  }

  it("中日文一个字算一个字宽", () => {
    expect(emWidth("セキュリティ")).toBe(6);
    expect(emWidth("")).toBe(0);
  });
});

describe("折成两行要多宽", () => {
  it("在空格处折，挑最匀的一处", () => {
    expect(twoLineWidth("Morning Gallery")).toBe(Math.max(emWidth("Morning"), emWidth("Gallery")));
    expect(twoLineWidth("A Very LongWord")).toBe(emWidth("LongWord"));
  });

  it("中日文哪里都能折，留一个字的余地", () => {
    expect(twoLineWidth("経営戦略マネジメント")).toBe(6);
  });

  it("一个英文词、太短的名字不折", () => {
    expect(twoLineWidth("CloudBurst")).toBeUndefined();
    expect(twoLineWidth("法務")).toBeUndefined();
  });
});
