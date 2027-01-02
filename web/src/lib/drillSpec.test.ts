import { describe, expect, it } from "vitest";
import type { DrillContext } from "./claims";
import { allTopicsHref, backHref, contextFromSearch, drillHref, inPool, isShrinking, listParams, parseVia, pickHref, randomStartHref, retiredHref, setBackHref, setHref, topicHref } from "./drillSpec";
import { pickContextFromForm } from "./pickForm";

/** drillHref 产出的 URL 再解析回来 —— 首页「继续」就是走这一圈。 */
const roundTrip = (c: DrillContext) => {
  const url = new URL(drillHref("x", c, { i: 3 }), "http://h");
  const sp: Record<string, string> = {};
  url.searchParams.forEach((v, k) => (sp[k] = v));
  return contextFromSearch(sp);
};

describe("URL ⇄ 出处 往返不丢东西", () => {
  it.each<[string, DrillContext]>([
    ["4.1 一套卷子", { mode: "year", session: "2026r08" }],
    ["4.1 单套题库的空串卷子 + 题号段", { mode: "year", session: "", noFrom: 101, noTo: 200 }],
    ["4.2 标签并集", { mode: "domain", tagIds: [3, 4, 5] }],
    ["按术语", { mode: "domain", tagIds: [3], termId: 9 }],
    ["4.3 考点 ∧ 考纲域", { mode: "pick", status: "all", tagIds: [7, 8], withinTagIds: [1, 2] }],
    ["4.3 错题 ∧ 标签 ∧ 卷子", { mode: "pick", status: "wrong", tagIds: [7], session: "s1" }],
    ["收藏里的错题", { mode: "pick", status: "wrong", bookmarkedOnly: true }],
    ["4.3 全部（status 缺省回 all）", { mode: "pick", status: "all" }],
    ["4.3 打乱顺序", { mode: "pick", status: "unseen", tagIds: [3], seed: 42 }],
    ["停用速查里的一条", { mode: "pick", retiredItem: "old-thing-2" }],
    ["4.4 随机", { mode: "random", seed: 12345, count: 10 }],
    ["旧：标签", { mode: "tag", tagId: 9 }],
    ["旧：有分歧", { mode: "contested" }],
    ["旧：没做过", { mode: "unseen" }],
    ["旧：全部", { mode: "all" }],
  ])("%s", (_, c) => {
    expect(roundTrip(c)).toEqual(c);
  });
});

// 题目列表页（#44）与刷题页必须是同一个集合：列表第 i 行 = 刷题页 offset i
describe("题目列表页 URL 与刷题页写出同一个集合", () => {
  it.each<[string, DrillContext]>([
    ["4.1 单套题库的题号段", { mode: "year", session: "", noFrom: 101, noTo: 200 }],
    ["4.1 一套卷子", { mode: "year", session: "2026r08" }],
    ["4.2 标签并集", { mode: "domain", tagIds: [3, 4, 5] }],
  ])("%s", (_, c) => {
    const set = new URL(setHref("x", c), "http://h");
    const drill = new URL(drillHref("x", c), "http://h");
    expect(set.pathname).toBe("/banks/x/practice/set");
    expect(set.search).toBe(drill.search);
    const sp: Record<string, string> = {};
    set.searchParams.forEach((v, k) => (sp[k] = v));
    expect(contextFromSearch(sp)).toEqual(c);
  });
});

describe("认不出的 URL 不报错，回到整个题库", () => {
  it.each([
    [{ m: "year" }, "year 没有卷子也没有题号段"],
    [{ m: "domain" }, "domain 没有标签"],
    [{ m: "random", seed: "1" }, "random 缺题数"],
    [{ m: "random", seed: "-1", n: "10" }, "负种子"],
    [{ m: "nope" }, "未知入口"],
    [{ t: "abc" }, "脏标签"],
  ] as Array<[Record<string, string>, string]>)("%j（%s）", (sp) => {
    expect(contextFromSearch(sp)).toEqual({ mode: "all" });
  });
});

describe("出处 → 取题参数（与后端 drillQueryFromContext 同表）", () => {
  it("pick 的状态分别落到 mode / bookmarked / contested", () => {
    expect(listParams({ mode: "pick", status: "wrong" }).mode).toBe("wrong");
    expect(listParams({ mode: "pick", status: "unseen" }).mode).toBe("unseen");
    expect(listParams({ mode: "pick", status: "bookmarked" }).bookmarked).toBe(true);
    expect(listParams({ mode: "pick", status: "contested" }).contested).toBe(true);
  });
  it("domain 用并集（anyTag），旧 tag 用交集（tags）—— 两个参数不能混", () => {
    expect(listParams({ mode: "domain", tagIds: [1, 2] })).toEqual({ anyTag: [1, 2] });
    expect(listParams({ mode: "tag", tagId: 1 })).toEqual({ tags: [1] });
  });
  it("random = 种子 + 前 N 题", () => {
    expect(listParams({ mode: "random", seed: 5, count: 20 })).toEqual({ seed: 5, take: 20 });
  });
});

describe("会缩短的集合", () => {
  it.each<[DrillContext, boolean]>([
    [{ mode: "pick", status: "wrong" }, true],
    [{ mode: "pick", status: "unseen" }, true],
    [{ mode: "unseen" }, true],
    [{ mode: "due" }, true],
    [{ mode: "pick", status: "bookmarked" }, false],
    [{ mode: "year", session: "s" }, false],
    [{ mode: "random", seed: 1, count: 10 }, false],
  ])("%j → %s", (c, want) => {
    expect(isShrinking(c)).toBe(want);
  });
});

describe("取题条件", () => {
  it("按术语练只按术语取，⛔ 不带上当退路的考点", () => {
    expect(listParams({ mode: "domain", tagIds: [3], termId: 9 })).toEqual({ term: 9 });
  });
  it("收藏里的错题：两个条件都要", () => {
    expect(listParams({ mode: "pick", status: "wrong", bookmarkedOnly: true })).toMatchObject({ mode: "wrong", bookmarked: true });
    expect(listParams({ mode: "pick", status: "wrong" }).bookmarked).toBeUndefined();
  });
  it("考点与考纲域各是一组", () => {
    expect(listParams({ mode: "pick", status: "wrong", tagIds: [7], withinTagIds: [1] })).toMatchObject({ mode: "wrong", anyTag: [7], withinTag: [1] });
  });
});

describe("考点去哪", () => {
  it("一个考点到它自己的页面", () => {
    expect(topicHref("x", { tagIds: [3] })).toBe("/banks/x/topics/3");
    expect(topicHref("x", { tagIds: [3], merged: false, sectionId: "s2" })).toBe("/banks/x/topics/3");
  });
  it("并成一格的、一整个大类：到全部考点里的那个大类；不止一个大类的到页顶", () => {
    expect(topicHref("x", { tagIds: [3, 4], merged: true, sectionId: "rest" })).toBe("/banks/x/practice/topic#rest");
    expect(topicHref("x", { tagIds: [3, 4], sectionId: "s2" })).toBe("/banks/x/practice/topic#s2");
    expect(topicHref("x", { tagIds: [3, 4], merged: true })).toBe(allTopicsHref("x"));
    expect(topicHref("x", { tagIds: [5], merged: true, sectionId: "s9" })).toBe("/banks/x/practice/topic#s9");
  });
});

describe("返回去哪", () => {
  const group: DrillContext = { mode: "year", session: "", noFrom: 1, noTo: 100 };
  const topic: DrillContext = { mode: "domain", tagIds: [3] };
  it("写了从哪来就回哪", () => {
    expect(backHref("x", group, "year")).toBe("/banks/x/practice/year");
    expect(backHref("x", topic, "home")).toBe("/");
    expect(backHref("x", topic, "history")).toBe("/banks/x");
    expect(backHref("x", { mode: "pick", status: "bookmarked" }, "bookmarks")).toBe("/bookmarks");
    expect(backHref("x", { mode: "pick", status: "wrong", bookmarkedOnly: true })).toBe("/bookmarks");
  });
  it("没写的照这批题的入口推", () => {
    expect(backHref("x", group)).toBe(setHref("x", group));
    expect(backHref("x", topic)).toBe(setHref("x", topic));
    expect(backHref("x", { mode: "domain", tagIds: [3], termId: 9 })).toBe("/banks/x/glossary/9");
    expect(backHref("x", { mode: "random", seed: 1, count: 10 })).toBe("/banks/x/practice/random");
    expect(backHref("x", { mode: "unseen" })).toBe("/");
  });
  it("从首页进到题目列表、再做题：退回列表，再退回首页", () => {
    const list = backHref("x", topic, "set:home");
    expect(list).toBe(setHref("x", topic, "home"));
    expect(setBackHref("x", topic, "home")).toBe("/");
    expect(setBackHref("x", topic)).toBe("/banks/x/practice/domain");
    expect(backHref("x", topic, "topic")).toBe("/banks/x/topics/3");
    expect(backHref("x", { mode: "pick", status: "wrong", tagIds: [3] }, "topic")).toBe("/banks/x/topics/3");
    expect(setBackHref("x", group)).toBe("/banks/x/practice/year");
  });
  it("自选条件：退回去条件一样不少", () => {
    const c: DrillContext = { mode: "pick", status: "wrong", tagIds: [7, 8], withinTagIds: [1], session: "", noFrom: 101, noTo: 200, seed: 42 };
    const back = new URL(backHref("x", c), "http://h");
    expect(back.pathname).toBe("/banks/x/practice/pick");
    expect(pickContextFromForm(back.searchParams)).toEqual(c);
    expect(pickHref("x", { mode: "pick", status: "all" })).toBe("/banks/x/practice/pick");
  });
  it("只认列出来的几个名字，⛔ 地址一律不收", () => {
    for (const bad of ["https://example.com", "//example.com", "/me", "set:https://example.com", "constructor", ""]) {
      expect(parseVia(bad), bad).toBeUndefined();
    }
    expect(parseVia("set:home")).toBe("set:home");
    expect(parseVia(undefined)).toBeUndefined();
  });
});

describe("停用速查里的「就练这些」", () => {
  const ctx: DrillContext = { mode: "pick", retiredItem: "old-thing" };
  it("取题只认那一条，⛔ 不叠别的条件", () => expect(listParams(ctx)).toEqual({ retiredItem: "old-thing" }));
  it("退出回到那一条", () => {
    expect(backHref("x", ctx)).toBe("/banks/x/practice/retired#old-thing");
    expect(retiredHref("x")).toBe("/banks/x/practice/retired");
  });
  it("地址里写得不像样的当没写", () => expect(contextFromSearch({ m: "pick", ret: "a/../b" }).retiredItem).toBeUndefined());
});

describe("按课练与只练精选", () => {
  const lesson: DrillContext = { mode: "domain", tagIds: [3], lesson: "s3-encryption" };
  const search = (href: string) => Object.fromEntries(new URL(href, "http://x").searchParams);

  it("写进地址再读回来是同一批题", () => {
    for (const c of [
      lesson, { ...lesson, featuredOnly: true },
      { mode: "year", session: "", noFrom: 1, noTo: 100, featuredOnly: true },
      { mode: "domain", tagIds: [1, 2], featuredOnly: true },
      { mode: "random", seed: 7, count: 10, featuredOnly: true },
      { mode: "pick", status: "wrong", tagIds: [4], featuredOnly: true },
    ] as DrillContext[]) expect(contextFromSearch(search(drillHref("b", c)))).toEqual(c);
  });

  it("按课取题时不再用标签；精选与其余条件一起用", () => {
    expect(listParams(lesson)).toEqual({ lesson: "s3-encryption" });
    expect(listParams({ ...lesson, featuredOnly: true })).toEqual({ lesson: "s3-encryption", featured: true });
    expect(listParams({ mode: "pick", status: "wrong", featuredOnly: true })).toMatchObject({ mode: "wrong", featured: true });
    expect(listParams({ mode: "random", seed: 7, count: 10, featuredOnly: true })).toEqual({ seed: 7, take: 10, featured: true });
    expect(listParams({ mode: "domain", tagIds: [1] })).not.toHaveProperty("featured");
  });

  it("术语与停用速查的那几批题是定死的，地址里写了精选也不理", () => {
    expect(contextFromSearch({ m: "domain", term: "5", f: "1" })).toEqual({ mode: "domain", tagIds: [], termId: 5 });
    expect(contextFromSearch({ m: "pick", ret: "tape", f: "1" })).toEqual({ mode: "pick", retiredItem: "tape" });
  });

  it("课的标识认不出就当没有", () => {
    expect(contextFromSearch({ m: "domain", l: "../x" })).toEqual({ mode: "all" });
  });

  it("从课里退出来回到那一课；练题页照现在的选择给出处", () => {
    expect(backHref("b", lesson)).toBe("/banks/b/practice/lesson#s3-encryption");
    expect(inPool({ mode: "year", noFrom: 1, noTo: 100 }, { featuredOnly: true })).toEqual({ mode: "year", noFrom: 1, noTo: 100, featuredOnly: true });
    expect(inPool({ mode: "year", noFrom: 1, noTo: 100 }, { featuredOnly: false })).toEqual({ mode: "year", noFrom: 1, noTo: 100 });
    expect(randomStartHref("b", 10, true)).toBe("/banks/b/practice/random/start?n=10&f=1");
    expect(randomStartHref("b", 10)).toBe("/banks/b/practice/random/start?n=10");
  });
});
