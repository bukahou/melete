import { expect, it } from "vitest";
import type { BankMeta } from "./claims";
import { outlineGroups } from "./outline";

const meta = { topicTree: [{ domain: "a", groups: [{ name: "一", topics: ["x", "库里没有"] }, { name: "二", topics: ["也没有"] }] }] } as unknown as BankMeta;
const topics = [{ v: "x" }, { v: "y" }];

it("考纲里有、题库里没有的考点跳过；空了的分组也跳过；没往下分的是空的", () => {
  expect(outlineGroups(meta, "a", topics, (t) => t.v)).toEqual([{ name: "一", topics: [{ v: "x" }] }]);
  expect(outlineGroups(meta, "b", topics, (t) => t.v)).toEqual([]);
  expect(outlineGroups({} as BankMeta, "a", topics, (t) => t.v)).toEqual([]);
});
