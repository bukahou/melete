import { createElement, type ReactNode } from "react";
import { describe, expect, it, vi } from "vitest";
import { createTranslator } from "next-intl";
import ja from "../../messages/ja.json";
import zh from "../../messages/zh.json";
import { renderPage } from "@/testing/renderPage";
import type { Activity, BankDetail, DrillContext, HomeHighlight, OpenSet, Progress, TopicMap as TopicMapData, TopicMapTopic } from "@/lib/claims";
import { studyGroups } from "@/lib/studyGroups";
import { TopicCard } from "@/components/topic/TopicCard";
import { GroupCard, OpenSetCard } from "./cards";
import { Hero } from "./Hero";
import { heroSlides } from "./heroSlides";
import { RecentPanel } from "./RecentPanel";
import { ScorePanel } from "./ScorePanel";
import { setLabel } from "./setLabel";
import { Shelf } from "./Shelf";
import { TopicMap } from "./TopicMap";

// 比界面上读得到的字、链接去哪、线和横条的位置，⛔ 不比样式类名。
vi.mock("next/link", () => ({
  default: ({ prefetch: _, ...props }: { prefetch?: boolean; children?: ReactNode }) => createElement("a", props),
}));

type Lang = "zh" | "ja";
const translator = (locale: Lang = "zh", namespace: "home" | "dash" | "mode" = "home") => createTranslator({ locale, messages: { zh, ja }[locale], namespace }) as never;
const t = translator();

async function show(node: ReactNode, locale: Lang = "zh") {
  const page = await renderPage(node, locale);
  return { ...page, hrefs: page.links.map((l) => l.href), label: /role="img" aria-label="([^"]*)"/.exec(page.html)?.[1] };
}

type PassGrade = NonNullable<Progress["passGrade"]>;
const passGrade = (over: Partial<PassGrade>): PassGrade => ({ remaining: 0, passRate: 72, safetyRate: 82, bands: [], ...over });
const score = (estimate: Progress["estimate"], pg?: PassGrade, locale: Lang = "zh") =>
  show(<ScorePanel t={translator(locale)} estimate={estimate} passGrade={pg} />, locale);

describe("首页 · 现在去考", () => {
  it("题还不够：不给数，说还差几题；有线，横条是空的", async () => {
    const { text, label, html } = await score({ remaining: 53 }, passGrade({ remaining: 53 }));
    expect(text).toContain("再做 53 题，就能知道离合格线还有多远");
    expect(text).not.toContain("%");
    expect(label).toBe("还没有预计；合格线 72%，安全线 82%");
    expect(html).not.toContain("width:");
  });

  it("四档各有各的说法，差几点照接口给的说", async () => {
    const cases = [
      [46, { grade: "D", next: { line: "pass", points: 26 } }, "离合格线还差 26 点，先打基础"],
      [69, { grade: "C", next: { line: "pass", points: 3 } }, "离合格线还差 3 点"],
      [75, { grade: "B", next: { line: "safety", points: 7 } }, "过了合格线但还不稳，离安全线差 7 点"],
      // 故意给对不上的数：⛔ 不自己用预计去减去比
      [69, { grade: "B", next: { line: "safety", points: 4 } }, "离安全线差 4 点"],
      [88, { grade: "A" }, "过了安全线，比较稳"],
    ] as const;
    for (const [rate, grade, says] of cases) {
      const { text } = await score({ rate, remaining: 0 }, passGrade(grade));
      expect(text).toContain(`${rate} %`);
      expect(text).toContain(says);
    }
    expect((await score({ rate: 69, remaining: 0 }, passGrade(cases[1][1]))).text).not.toContain("先打基础");
  });

  it("题库没有合格线：给预计，不说过不过，横条上没有线", async () => {
    const { text, label, html } = await score({ rate: 58, remaining: 0 });
    expect(text).toContain("这个题库没有官方合格线");
    expect(label).toBe("预计 58%；这个题库没有合格线");
    expect(text).not.toContain("安全");
    expect(html).toContain("width:58%");
    expect((await score({ remaining: 9 })).text).toContain("再做 9 题，就能估出现在能答对多少");
  });

  it("横条与线的位置就是接口给的百分比", async () => {
    const { html } = await score({ rate: 61, remaining: 0 }, passGrade({ grade: "C", passRate: 60, safetyRate: 70, next: { line: "safety", points: 9 } }));
    for (const at of ["width:61%", "left:60%", "left:70%"]) expect(html).toContain(at);
  });

  it("日文", async () => {
    const { text, label } = await score({ rate: 69, remaining: 0 }, passGrade({ grade: "C", next: { line: "pass", points: 3 } }), "ja");
    expect(text).toContain("合格ラインまであと 3 ポイント");
    expect(label).toBe("予想 69%。合格ライン 72%、安全ライン 82%");
  });
});

describe("首页 · 最近练了多少", () => {
  const activity = (counts: number[]): Activity => ({
    range: "30d", bucket: "day", timezone: "Asia/Tokyo",
    total: { attemptCount: counts.reduce((a, b) => a + b, 0), correctCount: 0, wrongCount: 0 },
    buckets: counts.map((attemptCount, i) => ({ date: `2026-12-0${i + 1}`, endDate: `2026-12-0${i + 1}`, attemptCount, correctCount: 0, wrongCount: 0 })),
  });
  const recent = (counts: number[], streakDays: number) => show(<RecentPanel t={t} locale="zh" activity={activity(counts)} streakDays={streakDays} />);

  it("写的是作答次数，⛔ 不写成题数；连着两天以上才说连续", async () => {
    const { text, label } = await recent([0, 4, 10, 2], 3);
    expect(text).toBe("最近 4 天 16 次，连续 3 天 12月1日 今天");
    expect(label).toContain("最多的一天 10 次");
    expect((await recent([0, 4], 1)).text).toContain("最近 2 天 4 次 12月1日");
  });

  it("一次都没做过", async () => {
    expect((await recent([0, 0], 0)).text).toContain("还没做题");
  });
});

const topic = (over: Partial<TopicMapTopic>): TopicMapTopic =>
  ({ tagIds: [1], name: "甲", localized: true, merged: false, questionCount: 50, seenCount: 0, wrongCount: 0, level: 0, ...over });
const bank = { slug: "demo", locale: "ja", meta: {} } as BankDetail;
const kit = { meta: {}, locale: "zh", t: translator("zh", "dash"), mode: translator("zh", "mode") };
const openSet = (context: DrillContext, over: Partial<OpenSet> = {}): OpenSet => ({ context, lastAt: "", offset: 42, total: 100, tags: [], ...over });
const slides = (...highlights: HomeHighlight[]) => heroSlides(t, bank, "zh", highlights, kit);

describe("首页 · 大图", () => {
  const practised = topic({ tagIds: [7], name: "Alpha", localized: false, seenCount: 30, wrongCount: 12, rate: 60 });
  const wrongOnly: DrillContext = { mode: "pick", status: "wrong", tagIds: [7] };

  it("接着做一个考点：说它做到哪了，按钮接到那一题", () => {
    const context: DrillContext = { mode: "domain", tagIds: [7] };
    const [s] = slides({ reason: "resume", topic: practised, set: openSet(context), groupName: "第一类", context, offset: 42 });
    expect(s).toMatchObject({ title: "Alpha", lang: "ja", eyebrow: "接着做 · 第一类", resuming: true, rate: "60%", facts: ["做过 30 / 50 题"], topicHref: "/banks/demo/topics/7" });
    expect(s.action).toEqual({ href: "/banks/demo/drill?m=domain&t=7&i=42&via=home", label: "接着第 43 题" });
  });

  it("接着做的不是一个考点：用那一组的名字，没有「看这个考点」", () => {
    const context: DrillContext = { mode: "random", seed: 3, count: 65 };
    const [s] = slides({ reason: "resume", set: openSet(context, { total: 65 }), context, offset: 42 });
    expect(s).toMatchObject({ title: "随机 65 题", lang: "zh", eyebrow: "接着做", facts: ["第 43 / 65 题"] });
    expect(s.topicHref).toBeUndefined();
  });

  it("会缩短的集合没有「第几题」，说还剩几题", () => {
    const [s] = slides({ reason: "resume", set: openSet(wrongOnly, { offset: 0, total: 9, tags: [{ id: 7, name: "Alpha" } as never] }), context: wrongOnly, offset: 0 });
    expect(s).toMatchObject({ title: "错题 · Alpha", facts: ["还剩 9 题"] });
    expect(s.action).toEqual({ href: "/banks/demo/drill?m=pick&t=7&st=wrong&via=home", label: "接着做，还剩 9 题" });
  });

  it("要补的重做错的；没有错的做没做过的；还没开始的从头做", () => {
    const unseenOnly: DrillContext = { mode: "pick", status: "unseen", tagIds: [7] };
    const fresh = topic({ tagIds: [9], name: "乙" });
    const all = slides(
      { reason: "weak", topic: practised, context: wrongOnly, practiceCount: 12, offset: 0 },
      { reason: "almost", topic: practised, context: unseenOnly, offset: 0 },
      { reason: "new", topic: fresh, context: { mode: "domain", tagIds: [9] }, offset: 0 },
    );
    expect(all.map((s) => [s.eyebrow, s.action.label])).toEqual([["先补这一块", "重做错的 12 题"], ["快拿稳了", "做没做过的题"], ["还没开始", "从第 1 题开始"]]);
    expect(all[2]).toMatchObject({ facts: ["50 题", "一题都还没做"], rate: undefined });
  });

  it("只练精选：说的是要重做的那几道精选，⛔ 不是这个考点一共错几题", () => {
    const [s] = slides({ reason: "weak", topic: practised, context: { ...wrongOnly, featuredOnly: true }, practiceCount: 2, offset: 0 });
    expect(s.action).toEqual({ href: "/banks/demo/drill?m=pick&t=7&st=wrong&f=1&via=home", label: "重做错的 2 题" });
  });

  it("画出来：第一项是标题，其余在小图里；封面读屏跳过", async () => {
    const items = slides({ reason: "weak", topic: practised, context: wrongOnly, practiceCount: 12, offset: 0 }, { reason: "new", topic: topic({ name: "乙" }), context: { mode: "domain", tagIds: [1] }, offset: 0 });
    const { html, links } = await show(<Hero slides={items} />);
    expect(/<h1[^>]*>(.*?)<\/h1>/.exec(html)?.[1]).toBe("Alpha");
    expect(links.map((l) => l.name)).toEqual(["重做错的 12 题", "看这个考点"]);
    expect([...html.matchAll(/<button[^>]*aria-pressed="(\w+)"[^>]*>.*?<span[^>]*>(.*?)<\/span>/g)].map((m) => [m[2], m[1]])).toEqual([["Alpha", "true"], ["乙", "false"]]);
    for (const canvas of html.match(/<canvas[^>]*>/g) ?? []) expect(canvas).toContain('aria-hidden="true"');
    expect((await show(<Hero slides={items.slice(0, 1)} />)).html).not.toContain("<button");
  });
});

describe("首页 · 卡片", () => {
  const common = { slug: "demo", bankLocale: "ja" };

  it("做过的考点写正确率与做过几题；没做过的没有正确率", async () => {
    const seen = await show(<TopicCard {...common} topic={topic({ tagIds: [7], name: "第一分野", localized: false, seenCount: 30, rate: 60 })} />);
    expect(seen.text).toBe("第一分野 60% 做过 30 / 50 题");
    expect(seen.html).toContain('lang="ja"');
    expect(seen.hrefs).toEqual(["/banks/demo/topics/7"]);
    expect((await show(<TopicCard {...common} topic={topic({})} />)).text).toBe("甲 50 题，还没做");
  });
  it("看掌握程度时：没做过的与要补的用字也分得清", async () => {
    const wall = async (over: Partial<TopicMapTopic>) => show(<TopicCard {...common} byStanding topic={topic(over)} />);
    const weak = await wall({ seenCount: 30, rate: 40, level: 1, standing: "weak" });
    expect(weak.text).toBe("甲 40% 要补 做过 30 / 50 题");
    expect(weak.html).toContain('data-level="1"');
    expect((await wall({ standing: "unseen" })).text).toBe("甲 50 题，还没做");
    expect((await wall({ seenCount: 50, rate: 96, level: 5, standing: "steady" })).text).toBe("甲 96% 拿稳 做过 50 / 50 题");
  });
  it("并成一格的：去全部考点里它那个大类", async () => {
    const merged = await show(<TopicCard {...common} topic={topic({ tagIds: [3, 4], merged: true, sectionId: "s2" })} />);
    expect(merged.hrefs).toEqual(["/banks/demo/practice/topic#s2"]);
  });

  it("做到一半的一组：名字、到哪了、横条；会缩短的没有横条", async () => {
    const year = openSet({ mode: "year", session: "", noFrom: 101, noTo: 200 });
    const first = await show(<OpenSetCard t={t} slug="demo" set={year} label={setLabel(year, kit)} />);
    expect(first.text).toBe("第 101–200 题 第 43 / 100 题");
    expect(first.hrefs).toEqual(["/banks/demo/drill?m=year&s=&from=101&to=200&i=42&via=home"]);
    expect(first.html).toContain("width:42%");
    const wrong = openSet({ mode: "pick", status: "wrong" }, { offset: 0, total: 9 });
    const second = await show(<OpenSetCard t={t} slug="demo" set={wrong} label={setLabel(wrong, kit)} />);
    expect(second.text).toBe("错题 还剩 9 题");
    expect(second.html).not.toContain("width:");
  });

  it("一个大类：几个考点、做过几题都照接口给的；点了去全部考点里的那一类", async () => {
    const { text, hrefs } = await show(<GroupCard t={t} slug="demo" group={{ name: "存储", sectionId: "s3", localized: true, tagIds: [3, 4], topicCount: 2, questionCount: 80, seenCount: 25, topics: [] }} />);
    expect(text).toBe("存储 2 个考点 做过 25 / 80 题");
    expect(hrefs).toEqual(["/banks/demo/practice/topic#s3"]);
  });

  it("一排卡片：箭头有名字，一开始不能往前翻", async () => {
    const { html, links, text } = await show(<Shelf title="先补这几个" note="错得最多" more={{ href: "/all", label: "全部考点" }}><li>甲</li></Shelf>);
    expect(text).toContain("先补这几个 错得最多 全部考点");
    expect(links[0]).toMatchObject({ href: "/all", name: "全部考点" });
    expect(html).toMatch(/<button[^>]*aria-label="往前翻"[^>]*disabled/);
    expect(html).not.toMatch(/<button[^>]*aria-label="往后翻"[^>]*disabled/);
  });
});

describe("首页 · 知识地图", () => {
  const map: TopicMapData = {
    bankSlug: "demo",
    groups: [
      { name: "第一类", localized: true, topics: [topic({ tagIds: [7], name: "Long Service Name", shortName: "LSN", questionCount: 5, seenCount: 3, wrongCount: 1, rate: 67, marks: "yxy--" }), topic({ tagIds: [8], questionCount: 2, marks: "--" })] },
      { name: "其他", localized: true, topics: [topic({ sectionId: "rest", tagIds: [9, 10], name: "其他", merged: true, questionCount: 3, marks: "---" })] },
    ],
    weakest: { basis: "mistakes", topics: [] },
    domains: [],
  };
  const render = () => show(<TopicMap t={t} slug="demo" locale="zh" bankLocale="ja" map={map} />);

  it("每一格都读得到全名与数字；格子上写短名", async () => {
    const { links, html } = await render();
    expect(links.slice(1).map((l) => l.name)).toEqual([
      "Long Service Name，正确率 67%，共 5 题，做过 3 题，还错 1 题",
      "甲，共 2 题，还没做过",
      "其他，共 3 题，还没做过",
    ]);
    expect(html).toContain(">LSN<");
  });

  it("一个点一道题：每格交给画布的点数就是题数", async () => {
    const { html } = await render();
    expect([...html.matchAll(/data-marks="([^"]*)"/g)].map((m) => m[1])).toEqual(["yxy--", "--", "---"]);
  });

  it("点一格去那个考点；并成一格的去它那个大类；键盘能跳过整张图", async () => {
    const { hrefs } = await render();
    expect(hrefs).toEqual(["#after-map", "/banks/demo/topics/7", "/banks/demo/topics/8", "/banks/demo/practice/topic#rest"]);
  });

  it("三套位置都写好了，浏览器不用等脚本", async () => {
    const { html } = await render();
    for (const fit of ["narrow", "medium", "wide"]) {
      expect(html).toContain(`--height-${fit}:`);
      expect([...html.matchAll(new RegExp(`--${fit}:`, "g"))]).toHaveLength(2 + 3); // 两个大类的名字 + 三格
    }
  });
});

describe("题库怎么分组", () => {
  const withSessions = (sessions: BankDetail["stats"]["sessions"]) => ({ meta: {}, stats: { questionCount: 0, enrichedCount: 0, contestedCount: 0, sessions } }) as unknown as BankDetail;

  it("只有一套的按题号每 N 题一组，最后一组到最大的题号为止", () => {
    const groups = studyGroups(withSessions([{ session: "", questionCount: 240, noFrom: 1, noTo: 250 }]));
    expect(groups.map((g) => [g.ctx.noFrom, g.ctx.noTo])).toEqual([[1, 100], [101, 200], [201, 250]]);
  });

  it("有卷子的按卷子；一套都没有就没有组", () => {
    const sessions = ["a", "b"].map((session) => ({ session, questionCount: 5, noFrom: 1, noTo: 5 }));
    expect(studyGroups(withSessions(sessions)).map((g) => g.ctx.session)).toEqual(["a", "b"]);
    expect(studyGroups(withSessions([]))).toEqual([]);
  });
});
