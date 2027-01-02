import { expect, it } from "vitest";
import { displayWidth, longestPart } from "./labelWidth";

it("中日文一个字算两个字母宽", () => {
  expect(displayWidth("abc")).toBe(3);
  expect(displayWidth("知識a")).toBe(5);
});

it("最长的一截：英文按词，片假名按词，汉字封顶", () => {
  expect(longestPart("Long Service Name")).toBe(7);
  expect(longestPart("Site-to-Site")).toBe(5); // 连字符留在前一截
  expect(longestPart("アルゴリズムとプログラミング")).toBe(14); // プログラミング
  expect(longestPart("資料整理マネジメント")).toBe(12); // マネジメント
  expect(longestPart("安全性与身份与合规性管理")).toBe(12);
  expect(longestPart("アプリケーションプログラミング")).toBe(16);
});
