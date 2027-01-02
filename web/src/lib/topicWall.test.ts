import { describe, expect, it } from "vitest";
import type { TopicCatalog, TopicMapTopic, TopicStanding } from "./claims";
import { parseShow, showHref, wallGroups } from "./topicWall";

const topic = (name: string, standing: TopicStanding): TopicMapTopic =>
  ({ tagIds: [1], name, localized: true, merged: false, questionCount: 10, seenCount: 0, wrongCount: 0, level: 0, standing });
const catalog: TopicCatalog = {
  groups: [
    { sectionId: "s1", name: "甲类", localized: true, topics: [topic("一", "unseen"), topic("二", "weak"), topic("三", "learning")] },
    { sectionId: "s2", name: "乙类", localized: true, topics: [topic("四", "steady"), topic("五", "weak")] },
  ],
  counts: { all: 5, unseen: 1, weak: 2, steady: 1 },
};
const names = (show: Parameters<typeof wallGroups>[1]) => wallGroups(catalog, show).map((g) => [g.group.sectionId, ...g.topics.map((x) => x.name)]);

describe("全部考点里挑着看", () => {
  it("全部 = 每一个，次序不变", () => {
    expect(names("all")).toEqual([["s1", "一", "二", "三"], ["s2", "四", "五"]]);
  });
  it("挑出来的仍按大类分，空了的大类不出现", () => {
    expect(names("weak")).toEqual([["s1", "二"], ["s2", "五"]]);
    expect(names("unseen")).toEqual([["s1", "一"]]);
    expect(names("steady")).toEqual([["s2", "四"]]);
  });
  it("挑出来的个数就是接口给的数", () => {
    for (const show of ["unseen", "weak", "steady"] as const) {
      expect(wallGroups(catalog, show).flatMap((g) => g.topics)).toHaveLength(catalog.counts[show]);
    }
  });
  it("不认识的当没写", () => {
    for (const bad of [undefined, "", "learning", "constructor", ["weak"]]) expect(parseShow(bad)).toBe("all");
    expect(parseShow("weak")).toBe("weak");
  });
  it("全部不带参数", () => {
    expect(showHref("x", "all")).toBe("/banks/x/practice/topic");
    expect(showHref("x", "weak")).toBe("/banks/x/practice/topic?show=weak");
  });
});
