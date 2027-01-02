import { createElement, type ReactNode } from "react";
import { describe, expect, it, vi } from "vitest";
import type { DrillContext, QuestionStatusSet, RandomRound, TopicMapDomain } from "../../lib/claims";
import { cellsOfMarks, cellsOfSet, marksOf, type QuestionItem } from "../../lib/questionSet";
import { renderPage } from "../../testing/renderPage";
import { QuestionList } from "../QuestionList";
import { DomainCard } from "./DomainCard";
import { PickBrowser, type Facet } from "./PickBrowser";
import { QuestionGrid } from "./QuestionGrid";
import { RandomRounds } from "./RandomRounds";
import { SetTile } from "./SetTile";

vi.mock("next/link", () => ({
  default: ({ prefetch: _p, replace: _r, scroll: _s, ...props }: Record<string, unknown> & { children?: ReactNode }) => createElement("a", props),
}));

const status = (over: Partial<QuestionStatusSet>): QuestionStatusSet => ({ total: 3, answered: 0, correct: 0, wrong: 0, items: [], ...over });
const group: DrillContext = { mode: "year", session: "", noFrom: 101, noTo: 200 };

describe("历年 / 分组的一张卡", () => {
  const tile = (set: Partial<QuestionStatusSet>, over: { title?: string; named?: boolean } = {}) =>
    renderPage(<SetTile slug="demo" context={group} title="2" range="第 101 到 200 题" set={status(set)} {...over} />);

  it("一张卡两个去处：整张去题目，按钮直接做；读屏也分得清", async () => {
    const { links } = await tile({ answered: 40, correct: 30, wrong: 10, total: 100, firstUnseenOffset: 40 });
    expect(links).toMatchObject([
      { href: "/banks/demo/practice/set?m=year&s=&from=101&to=200", name: "第 101 到 200 题，看题目" },
      { href: "/banks/demo/drill?m=year&s=&from=101&to=200&i=40&via=year", name: "接着做，第 101 到 200 题" },
    ]);
  });
  it("有名字的考卷念名字，⛔ 不再写一遍题号", async () => {
    const { links, text } = await tile({ total: 80 }, { title: "某年春天", named: true });
    expect(links.map((l) => l.name)).toEqual(["某年春天，看题目", "开始，某年春天"]);
    expect(text).toContain("80 题，还没开始");
    expect(text).not.toContain("101");
  });
  it("没做过 = 开始，从第 1 题；都做过了 = 再做，从第 1 题", async () => {
    expect((await tile({ total: 100, firstUnseenOffset: 0 })).links[1]).toMatchObject({ name: "开始，第 101 到 200 题", href: "/banks/demo/drill?m=year&s=&from=101&to=200&via=year" });
    const { links, text } = await tile({ total: 100, answered: 100, correct: 83, wrong: 17 });
    expect(links[1]).toMatchObject({ name: "再做，第 101 到 200 题", href: "/banks/demo/drill?m=year&s=&from=101&to=200&via=year" });
    expect(text).toContain("做过 100 题，还错着 17 题");
  });
  it("没有错的说都对了；还错几题用接口给的，⛔ 不自己减", async () => {
    expect((await tile({ answered: 5, correct: 5 })).text).toContain("做过 5 题，都对了");
    expect((await tile({ answered: 9, correct: 1, wrong: 2, firstUnseenOffset: 1 })).text).toContain("做过 9 题，还错着 2 题");
  });
  it("一个点一道题，念得出总数", async () => {
    const { html } = await tile({ total: 3, answered: 2, correct: 1, wrong: 1, firstUnseenOffset: 2,
      items: [{ id: 1, externalNo: 1, bookmarked: false, lastCorrect: true }, { id: 2, externalNo: 2, bookmarked: false, lastCorrect: false }, { id: 3, externalNo: 3, bookmarked: false }] });
    expect(html).toContain('aria-label="3 题里做过 2 题，还错 1 题"');
    expect(html).toContain('<i class="right"></i><i class="wrong"></i><i></i>');
  });
  it("停用的题也占一个点，画得不一样；做对过的也照停用画", async () => {
    const { html } = await tile({ total: 1, items: [{ id: 1, externalNo: 1, bookmarked: false, retired: true, lastCorrect: true }, { id: 2, externalNo: 2, bookmarked: false, offset: 0 }] });
    expect(html).toContain('<i class="retired"></i><i></i>');
  });
});

describe("数字格", () => {
  const topicSet: DrillContext = { mode: "domain", tagIds: [7] };
  const marks = `${"y".repeat(100)}x-`;
  it("一段一百题；第几格就从第几题开始，字写的是第几题与上次对错", async () => {
    const first = await renderPage(<QuestionGrid slug="demo" context={topicSet} via="topic" cells={cellsOfMarks(marks)} />);
    expect(first.links).toHaveLength(100);
    expect(first.links[1]).toMatchObject({ href: "/banks/demo/drill?m=domain&t=7&i=1&via=topic", name: "第 2 题，上次对" });
    const rest = await renderPage(<QuestionGrid slug="demo" context={topicSet} via="topic" cells={cellsOfMarks(marks, 100)} current={101} />);
    expect(rest.links).toMatchObject([
      { href: "/banks/demo/drill?m=domain&t=7&i=100&via=topic", name: "第 101 题，上次错" },
      { href: "/banks/demo/drill?m=domain&t=7&i=101&via=topic", name: "第 102 题，没做过，做到这里" },
    ]);
  });
  it("按题号分的组写原来的题号，去的还是第几题", async () => {
    const { links, text } = await renderPage(<QuestionGrid slug="demo" context={group} cells={[{ n: 101, mark: "y", at: 0 }, { n: 103, mark: "-", at: 1 }]} />);
    expect(text).toBe("101 103");
    expect(links[1].href).toBe("/banks/demo/drill?m=year&s=&from=101&to=200&i=1");
  });
  it("停用的题占着格，念得出来，点了去看那道题；⛔ 后面的题不因为它挪一格", async () => {
    const items = [{ id: 11, externalNo: 101, bookmarked: false, offset: 0 }, { id: 12, externalNo: 102, bookmarked: false, retired: true }, { id: 13, externalNo: 103, bookmarked: false, offset: 1 }];
    const { links } = await renderPage(<QuestionGrid slug="demo" context={group} cells={cellsOfSet({ items, total: 2 })} current={1} />);
    expect(links).toMatchObject([
      { href: "/banks/demo/drill?m=year&s=&from=101&to=200", name: "第 101 题，没做过" },
      { href: "/questions/12", name: "第 102 题，停用" },
      { href: "/banks/demo/drill?m=year&s=&from=101&to=200&i=1", name: "第 103 题，没做过，做到这里" },
    ]);
  });
  it("每道题上次的对错写成一个字", () => {
    expect(marksOf({ items: [{ id: 1, externalNo: 1, bookmarked: false, lastCorrect: true }, { id: 2, externalNo: 2, bookmarked: false }, { id: 3, externalNo: 3, bookmarked: false, lastCorrect: false }] })).toBe("y-x");
  });
});

describe("按考纲域", () => {
  const domain = (over: Partial<TopicMapDomain> = {}): TopicMapDomain => ({ tagId: 1, name: "甲", localized: true, questionCount: 9, seenCount: 4, wrongCount: 3, ...over });
  it("只有一层：整张一个链接，带占考试几成", async () => {
    const { links, text, html } = await renderPage(<DomainCard domain={domain({ examWeight: 30 })} lang="zh" href="/a" />);
    expect(links.map((l) => l.href)).toEqual(["/a"]);
    expect(text).toContain("占考试 30%");
    expect(text).toContain("做过 4 题，还错着 3 题");
    expect(html).toMatch(/width:44\.4+%/);
  });
  it("考纲没给占比就不写", async () => {
    expect((await renderPage(<DomainCard domain={domain({ seenCount: 0 })} lang="zh" href="/a" />)).text).toBe("甲 9 题，还没开始");
  });
  it("三层：下面两层各有各的入口，次序不变", async () => {
    const none = { total: 2, answered: 0, wrong: 0 };
    const { links, text } = await renderPage(
      <DomainCard domain={domain()} lang="ja" href="/a" parts={[
        { title: "大分類", href: "/a/1", counts: { total: 5, answered: 5, wrong: 0 }, parts: [{ title: "中分類一", href: "/a/1/1", counts: none }, { title: "中分類二", href: "/a/1/2", counts: none }] },
        { title: "大分類二", href: "/a/2", counts: none },
      ]} />);
    expect(links.map((l) => l.href)).toEqual(["/a", "/a/1", "/a/1/1", "/a/1/2", "/a/2"]);
    expect(text).toContain("大分類 做过 5 题，都对了");
    expect(text).toContain("中分類一 2 题，还没开始");
  });
});

const item = (id: number, over: Partial<QuestionItem> = {}): QuestionItem => ({ id, no: id * 10, stem: `题干 ${id}`, last: null, bookmarked: true, ...over });
const marked: DrillContext = { mode: "pick", status: "bookmarked" };

describe("题目列表", () => {
  it("一行：题干、题号与考点、上次对错；点哪题从哪题开始，并记着从哪来", async () => {
    const { links, text } = await renderPage(<QuestionList slug="demo" context={group} via="set:home" start={50} items={[item(1, { last: true, topic: { name: "甲" } }), item(2, { last: false }), item(3)]} />);
    expect(links.map((l) => l.href)).toEqual([50, 51, 52].map((i) => `/banks/demo/drill?m=year&s=&from=101&to=200&i=${i}&via=set%3Ahome`));
    expect(text).toContain("题干 1 #10 · 甲 上次对 题干 2 #20 上次错 题干 3 #30 没做过");
  });
  it("当场取消收藏的：留在原处、不能点进去，后面的往前挪", async () => {
    const { links, text } = await renderPage(<QuestionList slug="demo" context={marked} items={[item(1), item(2), item(3)]} removed={new Set([2])} />);
    expect(links.map((l) => l.href)).toEqual(["/banks/demo/drill?m=pick&st=bookmarked", "/banks/demo/drill?m=pick&st=bookmarked&i=1"]);
    expect(text).toContain("题干 2 #20 已取消收藏");
  });
  it("一个考点自己的页面：写第几题，⛔ 不重复封面；先摆二十行", async () => {
    const many = Array.from({ length: 23 }, (_, i) => item(i + 1, { topic: { name: "甲" } }));
    const { links, text, html } = await renderPage(<QuestionList slug="demo" context={group} items={many} start={100} ofOneTopic />);
    expect(links).toHaveLength(20);
    expect(text).toContain("题干 1 第 101 题 · #10");
    expect(text).toContain("再看 3 题");
    expect(html).not.toContain("<canvas");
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

  const pressed = (html: string) => [...html.matchAll(/<button[^>]*aria-pressed="true"[^>]*>(.*?)<\/button>/g)].map((m) => m[1].replace(/<[^>]+>/g, ""));
  it("选项少的直接摆出来，选了的是按下去的；一个都没选时按着「全部」", async () => {
    const plain = await pick("");
    expect(plain.text).toContain("考点 全部考点 甲 乙 丙");
    expect(plain.text).toContain("范围 全部范围 第 1–100 题 第 101–200 题");
    expect(pressed(plain.html)).toEqual(["全部", "全部考点", "全部考纲域", "全部范围"]);
    expect(pressed((await pick("st=wrong&t=7&t=8&d=11,12&r=n:101-200")).html)).toEqual(["错题", "甲", "乙", "一之一", "第 101–200 题"]);
  });
  it("选项多的、还分层的：只摆选了的，其余点开再挑", async () => {
    const many = facet("考点", Array.from({ length: 30 }, (_, i) => ({ value: String(i + 1), label: `第${i + 1}个` })));
    const { text } = await pick("t=5", { topics: many });
    expect(text).toContain("考点 全部考点 第5个 选考点");
    expect(text).not.toContain("第6个");
    expect(text).toContain("全部考纲域 选考纲域");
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
