import { createElement, type ReactNode } from "react";
import { describe, expect, it, vi } from "vitest";
import type { DrillContext, QuestionStatusSet, RandomRound } from "../../lib/claims";
import type { QuestionItem } from "../../lib/questionSet";
import { renderPage } from "../../testing/renderPage";
import { QuestionList } from "../QuestionList";
import { DomainCard } from "./DomainCard";
import { GroupRow } from "./GroupRow";
import { PickBrowser, type Facet } from "./PickBrowser";
import { RandomRounds } from "./RandomRounds";

vi.mock("next/link", () => ({
  default: ({ prefetch: _p, replace: _r, scroll: _s, ...props }: Record<string, unknown> & { children?: ReactNode }) => createElement("a", props),
}));

const status = (over: Partial<QuestionStatusSet>): QuestionStatusSet => ({ total: 3, answered: 0, correct: 0, wrong: 0, items: [], ...over });
const group: DrillContext = { mode: "year", session: "", noFrom: 101, noTo: 200 };

describe("历年 / 分组的一行", () => {
  const row = (set: Partial<QuestionStatusSet>, locale?: "ja") =>
    renderPage(<GroupRow slug="demo" context={group} title="第 2 组" range="101 到 200" set={status(set)} />, locale);

  it("一行两个去处：组名去题目列表，按钮直接做；读屏也分得清", async () => {
    const { links } = await row({ answered: 40, correct: 30, wrong: 10, total: 100, firstUnseenOffset: 40 });
    expect(links).toMatchObject([
      { href: "/banks/demo/practice/set?m=year&s=&from=101&to=200", name: "第 2 组 101 到 200 ，看题目" },
      { href: "/banks/demo/drill?m=year&s=&from=101&to=200&i=40&via=year", name: "接着做，第 2 组" },
    ]);
  });
  it("没做过 = 开始，从第 1 题", async () => {
    const { links, text } = await row({ total: 100, firstUnseenOffset: 0 });
    expect(links[1]).toMatchObject({ name: "开始，第 2 组", href: "/banks/demo/drill?m=year&s=&from=101&to=200&via=year" });
    expect(text).toContain("还没开始");
  });
  it("都做过了 = 再做，从第 1 题", async () => {
    const { links, text } = await row({ total: 100, answered: 100, correct: 83, wrong: 17 });
    expect(links[1]).toMatchObject({ name: "再做，第 2 组", href: "/banks/demo/drill?m=year&s=&from=101&to=200&via=year" });
    expect(text).toContain("100 题，还错 17");
  });
  it("没有错的说都对了；还错几题用接口给的，⛔ 不自己减", async () => {
    expect((await row({ answered: 5, correct: 5 })).text).toContain("5 题，都对了");
    expect((await row({ answered: 9, correct: 1, wrong: 2, firstUnseenOffset: 1 })).text).toContain("9 题，还错 2");
  });
  it("一题一格，念得出总数", async () => {
    const { html } = await row({ total: 3, answered: 2, correct: 1, wrong: 1, firstUnseenOffset: 2,
      items: [{ id: 1, externalNo: 1, bookmarked: false, lastCorrect: true }, { id: 2, externalNo: 2, bookmarked: false, lastCorrect: false }, { id: 3, externalNo: 3, bookmarked: false }] });
    expect(html).toContain('aria-label="3 题里做过 2 题，还错 1 题"');
    expect(html).toContain('<i class="right"></i><i class="wrong"></i><i></i>');
  });
});

describe("按考纲域", () => {
  it("只有一层：整块一个链接，带占考试几成", async () => {
    const { links, text } = await renderPage(<DomainCard title="甲" href="/a" weight={30} set={status({ total: 9, answered: 4, correct: 1, wrong: 3 })} />);
    expect(links.map((l) => l.href)).toEqual(["/a"]);
    expect(text).toContain("占考试 30%");
    expect(text).toContain("做过 4 / 9 题，还错 3");
  });
  it("三层：下面两层各有各的入口，次序不变", async () => {
    const none = { total: 2, answered: 0, wrong: 0 };
    const { links, text } = await renderPage(
      <DomainCard title="分野" href="/a" set={status({})} parts={[
        { title: "大分類", href: "/a/1", counts: { total: 5, answered: 5, wrong: 0 }, parts: [{ title: "中分類一", href: "/a/1/1", counts: none }, { title: "中分類二", href: "/a/1/2", counts: none }] },
        { title: "大分類二", href: "/a/2", counts: none },
      ]} />);
    expect(links.map((l) => l.href)).toEqual(["/a", "/a/1", "/a/1/1", "/a/1/2", "/a/2"]);
    expect(text).toContain("大分類 做过 5 / 5 题，都对了");
    expect(text).toContain("中分類一 2 题，还没开始");
  });
});

const item = (id: number, over: Partial<QuestionItem> = {}): QuestionItem => ({ id, no: id * 10, stem: `题干 ${id}`, last: null, bookmarked: true, ...over });
const marked: DrillContext = { mode: "pick", status: "bookmarked" };

describe("题目列表", () => {
  it("一行：题号、题干、上次对错；点哪题从哪题开始，并记着从哪来", async () => {
    const { links, text } = await renderPage(<QuestionList slug="demo" context={group} via="set:home" start={50} items={[item(1, { last: true }), item(2, { last: false }), item(3)]} />);
    expect(links.map((l) => l.href)).toEqual([50, 51, 52].map((i) => `/banks/demo/drill?m=year&s=&from=101&to=200&i=${i}&via=set%3Ahome`));
    expect(text).toContain("#10 题干 1 上次对 #20 题干 2 上次错 #30 题干 3 没做过");
  });
  it("当场取消收藏的：留在原处、不能点进去，后面的往前挪", async () => {
    const { links, text } = await renderPage(<QuestionList slug="demo" context={marked} items={[item(1), item(2), item(3)]} removed={new Set([2])} />);
    expect(links.map((l) => l.href)).toEqual(["/banks/demo/drill?m=pick&st=bookmarked", "/banks/demo/drill?m=pick&st=bookmarked&i=1"]);
    expect(text).toContain("#20 题干 2 已取消收藏");
  });
});

describe("自选条件", () => {
  const facet = (title: string, options: Facet["options"]): Facet => ({ title, any: `全部${title}`, options });
  const facets = {
    topics: facet("考点", [{ value: "7", label: "甲" }, { value: "8", label: "乙" }, { value: "9", label: "丙" }]),
    domains: facet("考纲域", [{ value: "1", label: "一", children: [{ value: "11,12", label: "一之一" }] }, { value: "2", label: "二" }]),
    range: facet("范围", [{ value: "n:1-100", label: "第 1–100 题" }, { value: "n:101-200", label: "第 101–200 题" }]),
  };
  const pick = (initial: string, over: Partial<typeof facets> = {}) =>
    renderPage(<PickBrowser slug="demo" initial={initial} statuses={[{ value: "all", label: "全部" }, { value: "wrong", label: "错题" }]} facets={{ ...facets, ...over }} />);

  it("条件上写着选了什么；没选写全部", async () => {
    expect((await pick("")).text).toContain("全部 错题 全部考点 全部考纲域 全部范围");
    const { text, html } = await pick("st=wrong&t=7&t=8&d=11,12&r=n:101-200");
    expect(text).toContain("甲 等 2 个 一之一 第 101–200 题");
    expect(html).toMatch(/aria-pressed="true"[^>]*>错题/);
  });
  it("打乱的种子在地址里：进来就是打乱的", async () => {
    expect((await pick("seed=5")).text).toContain("已打乱");
    expect((await pick("")).text).toContain("打乱顺序");
  });
  it("只有一种可选的条件不显示", async () => {
    expect((await pick("", { range: facet("范围", [{ value: "s:x", label: "唯一的卷子" }]) })).text).not.toContain("全部范围");
  });
});

describe("最近几轮随机", () => {
  const round = (over: Partial<RandomRound>): RandomRound =>
    ({ context: { mode: "random", seed: 7, count: 20 }, lastAt: "2026-01-01T00:00:00Z", total: 20, answered: 20, correct: 14, rate: 70, ...over });
  it("没有记录就整段不显示", async () => {
    expect((await renderPage(<RandomRounds slug="demo" rounds={[]} />)).html).toBe("");
  });
  it("点了到那一轮的小结；没做完的照实写", async () => {
    const { links, text } = await renderPage(<RandomRounds slug="demo" rounds={[round({}), round({ context: { mode: "random", seed: 8, count: 20 }, answered: 12, correct: 9, rate: 75 })]} />);
    expect(links.map((l) => l.href)).toEqual(["/banks/demo/drill?m=random&seed=7&n=20&i=20", "/banks/demo/drill?m=random&seed=8&n=20&i=20"]);
    expect(text).toContain("20 题，对 14 70%");
    expect(text).toContain("20 题做了 12，对 9 75%");
  });
});
