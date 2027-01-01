import { expect, it } from "vitest";
import { recentTime } from "./format";

it("今天、昨天带上时刻，再早写月日，隔了大半年才带年份", () => {
  const now = new Date(2027, 0, 1, 0, 30);
  const write = (...at: [number, number, number, number, number]) => recentTime(new Date(...at), now, "zh");
  expect(write(2027, 0, 1, 0, 5)).toBe("今天 0:05");
  expect(write(2026, 11, 31, 23, 50)).toBe("昨天 23:50"); // 只隔四十分钟，但已经是昨天
  expect(write(2026, 11, 30, 23, 50)).toBe("12月30日");
  expect(write(2026, 0, 3, 9, 0)).toBe("2026年1月3日");
});
