import { createElement, type ReactNode } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import type { Activity, BankCurrency, BankLessons, Progress, TagStat, TopicMapTopic, TopicPage as TopicData } from "@/lib/claims";
import { renderPage } from "@/testing/renderPage";

// 整页一起画：接口给什么，页面就该是什么样。接口、跳转、地址栏都是假的。
const nav = vi.hoisted(() => ({ search: "" }));
vi.mock("next/link", () => ({
  default: ({ prefetch: _p, replace: _r, scroll: _s, ...props }: Record<string, unknown> & { children?: ReactNode }) => createElement("a", props),
}));
vi.mock("next/navigation", () => ({
  redirect: (to: string) => { throw new Error(`去 ${to}`); },
  notFound: () => { throw new Error("找不到"); },
  unstable_rethrow: () => undefined,
  useRouter: () => ({ refresh: () => undefined }),
  useSearchParams: () => new URLSearchParams(nav.search),
}));
vi.mock("next-intl/server", async () => {
  const { createTranslator } = await import("next-intl");
  const { default: zh } = await import("@/messages/zh.json");
  return { getLocale: async () => "zh", getTranslations: async (namespace: string) => createTranslator({ locale: "zh", messages: zh, namespace: namespace as never }) };
});
const api = vi.hoisted(() => {
  const names = ["getBank", "getMyActivity", "getMyOverview", "getMyProgress", "getMyTagStats", "summarizeQuestions", "listQuestions", "resolveStudyBank", "getTerm", "listTerms",
    "listTopics", "getTopic", "getQuestion", "listQuestionStatuses", "listAxisTags", "listBankTags", "getBankCurrency", "getMyPracticePool", "getBankLessons", "getMyQuestionState", "getMyRandomRounds"] as const;
  return Object.fromEntries(names.map((n) => [n, vi.fn()])) as Record<(typeof names)[number], ReturnType<typeof vi.fn>>;
});
vi.mock("@/lib/api", () => ({ ...api, ApiError: class extends Error { constructor(readonly status: number) { super(); } } }));

const { default: HistoryPage } = await import("./banks/[slug]/page");
const { default: BookmarksPage } = await import("./bookmarks/page");
const { default: TermPage } = await import("./banks/[slug]/glossary/[id]/page");
const { default: GlossaryPage } = await import("./banks/[slug]/glossary/page");
const { default: TopicWallPage } = await import("./banks/[slug]/practice/topic/page");
const { default: RetiredPage } = await import("./banks/[slug]/practice/retired/page");
const { default: YearPage } = await import("./banks/[slug]/practice/year/page");
const { default: LessonPage } = await import("./banks/[slug]/practice/lesson/page");
const { default: PickPage } = await import("./banks/[slug]/practice/pick/page");
const { optionsNamed } = await import("@/components/practice/FilterDialog");
const { default: RandomPage } = await import("./banks/[slug]/practice/random/page");
const { default: SetPage } = await import("./banks/[slug]/practice/set/page");
const { default: QuestionPage } = await import("./questions/[id]/page");
const { default: TopicPage } = await import("./banks/[slug]/topics/[tagId]/page");

const bank = {
  slug: "demo", name: "示例", stats: { questionCount: 200, sessions: [{ session: "", noFrom: 1, noTo: 200, questionCount: 200 }] },
  meta: { tagTypes: { domain: { label: { zh: "考纲域" }, weights: { "1": 30 } }, topic: { label: { zh: "考点" } } } },
};
const progress = (over: Partial<Progress>): Progress => ({
  bankSlug: "demo", questionCount: 200, seenCount: 120, unseenCount: 80, correctCount: 90, wrongCount: 30, unsureCount: 0, attemptCount: 345, attemptCorrectCount: 200, dueCount: 0,
  recent: { windowDays: 7, attemptCount: 40, rate: 60 }, estimate: { rate: 69, remaining: 0 },
  passGrade: { grade: "C", remaining: 0, passRate: 72, safetyRate: 82, next: { line: "pass", points: 3 }, bands: [] }, ...over,
});
const stats = (attemptCount: number) => ({ attemptCount, correctCount: 0, wrongCount: 0 });
const activity = (range: Activity["range"], counts: number[], bucket: Activity["bucket"] = "day"): Activity => ({
  range, bucket, timezone: "UTC", total: stats(counts.reduce((a, b) => a + b, 0)),
  buckets: counts.map((n, i) => ({ date: `2026-01-0${i + 1}`, endDate: `2026-01-0${i + 1}`, ...stats(n), ...(n > 0 ? { rate: 50 } : {}) })),
});
const stat = (tagId: number, name: string, total: number, questionCount: number, correct: number): TagStat =>
  ({ tagId, type: "topic", value: name, name, localized: true, total, questionCount, correct, wrong: total - correct, rate: total ? (correct / total) * 100 : 0 });
const at = <T extends object>(search: T) => ({ params: Promise.resolve({ slug: "demo" }), searchParams: Promise.resolve(search) });

beforeEach(() => {
  nav.search = "";
  api.getBank.mockResolvedValue(bank);
  api.getMyPracticePool.mockResolvedValue({ featuredOnly: false, featuredCount: 0, questionCount: 200 });
  api.getMyProgress.mockResolvedValue(progress({}));
  api.getMyActivity.mockImplementation(async (range: Activity["range"]) => (range === "7d" ? activity("7d", [9, 9, 4]) : activity(range, [3, 0, 2])));
  api.getMyOverview.mockResolvedValue({ todayCount: 1, streakDays: 12, seenTotal: 1 });
  api.getMyTagStats.mockImplementation(async (type: string) => (type === "domain"
    ? [{ ...stat(1, "甲域", 10, 40, 4), type: "domain", value: "domain-1" }]
    : [stat(5, "弱的", 10, 20, 2), stat(6, "没做过的", 0, 9, 0)]));
});

describe("学习履历", () => {
  const page = async (search: { range?: string; all?: string } = {}) => renderPage(await HistoryPage(at(search)));

  it("一句话与首页同一套说法，四块数都是接口给的", async () => {
    const { text } = await page();
    expect(text).toContain("离合格线还差 3 点");
    for (const s of ["做过的题，共 200 120", "现在去考，预计能答对 69 %", "近 7 天作答，总共 345 次 22", "连续在做 12 天"]) expect(text, s).toContain(s);
    expect(text).not.toContain("前 ±"); // 没得比的时候不写
  });
  it.each([
    [{ rate: undefined, remaining: 53 }, { remaining: 53, passRate: 72, safetyRate: 82, bands: [] }, "再做 53 题，就能知道离合格线还有多远"],
    [{ rate: 46, remaining: 0 }, { grade: "D", remaining: 0, passRate: 72, safetyRate: 82, next: { line: "pass", points: 26 }, bands: [] }, "离合格线还差 26 点，先打基础"],
    [{ rate: 76, remaining: 0 }, { grade: "B", remaining: 0, passRate: 72, safetyRate: 82, next: { line: "safety", points: 6 }, bands: [] }, "过了合格线但还不稳，离安全线差 6 点"],
    [{ rate: 90, remaining: 0 }, { grade: "A", remaining: 0, passRate: 72, safetyRate: 82, bands: [] }, "过了安全线，比较稳"],
    [{ rate: 58, remaining: 0 }, undefined, "这个题库没有官方合格线"],
  ])("其余五种情况：%j", async (estimate, passGrade, said) => {
    api.getMyProgress.mockResolvedValue(progress({ estimate, passGrade } as Partial<Progress>));
    const { text, html } = await page();
    expect(text).toContain(said);
    expect(html.includes('class="safety"')).toBe(passGrade !== undefined); // 没有安全线就不画
  });
  it("预计比两周前变了多少，负数也写得清", async () => {
    api.getMyProgress.mockResolvedValue(progress({ estimate: { rate: 60, remaining: 0, change: { days: 14, points: -4 } } }));
    expect((await page()).text).toContain("现在去考，预计能答对，比两周前 −4 点 60 %");
  });
  it("期间写在地址里，缺省与认不出的都是近 30 天；换期间、展开考点互不丢", async () => {
    const { links } = await page({ range: "90d", all: "1" });
    expect(api.getMyActivity).toHaveBeenCalledWith("90d", "demo");
    expect(links.filter((l) => ["近 30 天", "近 90 天", "全部"].includes(l.name)).map((l) => [l.href, l.current])).toEqual([
      ["/banks/demo?all=1", undefined], ["/banks/demo?range=90d&all=1", "true"], ["/banks/demo?range=all&all=1", undefined],
    ]);
    expect((await page({ range: "1y" })).links.find((l) => l.current)?.name).toBe("近 30 天");
  });
  it("图：说的是作答次数，⛔ 不说题数；没有作答的日子不画点，读屏的表也不列", async () => {
    const { html, text } = await page();
    expect(text).toContain("每天的作答次数");
    expect(html.match(/class="chart-rate".*?<\/div>/)?.[0].match(/<i /g)).toHaveLength(2);
    expect(html).not.toContain("<polyline"); // 中间断了一天，两头连不起来
    expect(text).toContain("1月1日 3 50% 1月3日 2 50%");
    expect(html).toContain('aria-valuetext="1月3日，2 次 · 正确率 50%"');
  });
  it("按周、按月时标题跟着变", async () => {
    api.getMyActivity.mockResolvedValue(activity("all", [3, 1], "week"));
    expect((await page({ range: "all" })).text).toContain("每周的作答次数");
  });
  it("这段时间没作答：说一句，给全部；⛔ 不画空图", async () => {
    api.getMyActivity.mockResolvedValue(activity("30d", [0, 0, 0]));
    const { html, text, links } = await page();
    expect(text).toContain("这段时间没有作答");
    expect(html).not.toContain("role=\"slider\"");
    expect(links.some((l) => l.name === "看全部" && l.href === "/banks/demo?range=all")).toBe(true);
  });
  it("新用户：不画空图，给做第一题；考纲域照列", async () => {
    api.getMyProgress.mockResolvedValue(progress({ seenCount: 0, attemptCount: 0, estimate: { remaining: 65 }, passGrade: { remaining: 65, passRate: 72, safetyRate: 82, bands: [] } }));
    const { html, text, links } = await page();
    expect(html).not.toContain("role=\"slider\"");
    expect(links.find((l) => l.name === "做第一题")?.href).toBe("/banks/demo/drill?m=year&s=&from=1&to=100&via=history");
    expect(text).toContain("1 个考纲域 "); // 谁都还看不出弱不弱，不说「弱的在前」
    expect(text).toContain("甲域");
    expect(text).not.toContain("弱的在前");
  });
  it("表：考点去它自己的页面，考纲域去题目列表、从那里退回履历；没做过的写 —，⛔ 不写 0%", async () => {
    const { links } = await page();
    expect(links.filter((l) => / 题 /.test(l.name))).toMatchObject([
      { href: "/banks/demo/practice/set?m=domain&t=1&via=history", name: "甲域 占考试 30% 10 / 40 题 40%" },
      { href: "/banks/demo/topics/5", name: "弱的 10 / 20 题 20%" },
      { href: "/banks/demo/topics/6", name: "没做过的 0 / 9 题 —" },
    ]);
    expect(links.find((l) => l.name === "全部考点")?.href).toBe("/banks/demo/practice/topic");
  });
  it("考纲再往下分的：分组列在考纲域下面，去的是它那几个考点的题", async () => {
    api.getBank.mockResolvedValue({ ...bank, meta: { ...bank.meta, topicTree: [{ domain: "domain-1", groups: [{ name: "一组", topics: ["弱的", "没做过的"] }] }] } });
    api.summarizeQuestions.mockResolvedValue({ total: 29, answered: 10, correct: 2, wrong: 8 });
    const { links } = await page();
    expect(links.find((l) => l.name.startsWith("一组"))).toMatchObject({ href: "/banks/demo/practice/set?m=domain&t=5%2C6&via=history", name: "一组 10 / 29 题 20%" });
  });
});

const mapTopic = (tagId: number, name: string, over: Partial<TopicMapTopic> = {}): TopicMapTopic =>
  ({ tagIds: [tagId], name, localized: true, merged: false, questionCount: 3, seenCount: 0, wrongCount: 0, level: 0, standing: "unseen", sectionId: "s1", ...over });
const weak = mapTopic(5, "弱的", { questionCount: 20, seenCount: 10, wrongCount: 8, rate: 20, level: 1, standing: "weak" });
const catalog = {
  groups: [
    { sectionId: "s1", name: "甲类", localized: true, questionCount: 23, topics: [weak, mapTopic(6, "没做过的")] },
    { sectionId: "s2", name: "乙类", localized: true, questionCount: 3, topics: [mapTopic(7, "拿稳的", { seenCount: 3, rate: 100, level: 5, standing: "steady", sectionId: "s2" })] },
  ],
  counts: { all: 3, unseen: 1, weak: 1, steady: 1 },
};

describe("全部考点", () => {
  beforeEach(() => {
    api.listTopics.mockResolvedValue(catalog);
    api.summarizeQuestions.mockResolvedValue({ total: 1018, answered: 743, correct: 512, wrong: 231 });
  });
  const page = async (show?: string) => renderPage(await TopicWallPage(at({ show })));

  it("页头的数是整个题库的；练法五种，这一种是当前", async () => {
    const { text, links } = await page();
    expect(text).toContain("练题 1,018 题 做过 743 题，还错着 231 题");
    expect(links.slice(0, 5).map((l) => [l.name, l.href.split("/").at(-1), l.current])).toEqual([
      ["考点", "topic", "page"], ["考纲域", "domain", undefined], ["分组", "year", undefined], ["随机", "random", undefined], ["自选", "pick", undefined],
    ]);
  });
  it("按大类排，能跳到每个大类；没做过的与要补的用字分得清", async () => {
    const { text, html, links } = await page();
    for (const s of ["甲类 2 个考点，23 题", "弱的 20% 要补 做过 10 / 20 题", "没做过的 3 题，还没做", "拿稳的 100% 拿稳 做过 3 / 3 题"]) expect(text, s).toContain(s);
    expect(links.filter((l) => l.href.startsWith("#")).map((l) => l.href)).toEqual(["#s1", "#s2"]);
    for (const id of ["s1", "s2"]) expect(html).toContain(`<section id="${id}"`);
  });
  it("挑着看：只剩那一种，空了的大类不出现；数是接口给的", async () => {
    const { text, links } = await page("weak");
    expect(text).toContain("全部 3 没做过 1 要补 1 拿稳 1");
    expect(links.find((l) => l.current === "true")?.name).toBe("要补 1");
    expect(text).toContain("甲类 1 个考点");
    expect(links.filter((l) => l.href.includes("/topics/")).map((l) => l.href)).toEqual(["/banks/demo/topics/5"]);
    expect(text).not.toContain("乙类");
  });
  it("挑出来一个都没有：说一句，给回到全部", async () => {
    api.listTopics.mockResolvedValue({ groups: [catalog.groups[1]], counts: { all: 1, unseen: 0, weak: 0, steady: 1 } });
    const { text, links } = await page("unseen");
    expect(text).toContain("现在一个都没有");
    expect(links.at(-1)).toMatchObject({ name: "看全部考点", href: "/banks/demo/practice/topic" });
  });
});

describe("考点页", () => {
  const own = { mode: "domain" as const, tagIds: [5] };
  const data = (over: Partial<TopicData> = {}): TopicData => ({
    topic: { ...weak, marks: `${"yx".repeat(5)}${"-".repeat(10)}` }, summary: "一句说明", groupName: "甲类", sharePercent: 2, lastAt: "2026-01-01T00:00:00Z",
    next: { kind: "resume", context: own, offset: 10 }, wrong: { count: 8, context: { mode: "pick", status: "wrong", tagIds: [5] } }, unseen: { count: 10, context: { mode: "pick", status: "unseen", tagIds: [5] } },
    siblings: [mapTopic(6, "没做过的")], terms: [{ id: 9, name: "乙", localized: true, questionCount: 4 }], termCount: 12, termCategory: "弱的", ...over,
  });
  const page = async (search: { p?: string } = {}, tagId = "5") => renderPage(await TopicPage({ params: Promise.resolve({ slug: "demo", tagId }), searchParams: Promise.resolve(search) }));
  const numbers = (links: { href: string; name: string }[]) => links.filter((l) => /^第 \d+ 题，/.test(l.name));
  beforeEach(() => {
    api.getTopic.mockResolvedValue(data());
    api.listQuestions.mockResolvedValue({ total: 20, items: [{ id: 1, externalNo: 31, stem: "题干", tagIds: [5], lastCorrect: true, bookmarked: false }] });
  });

  it("并进别的考点之前的旧地址：换成现在那个考点的", async () => {
    await expect(page({}, "99")).rejects.toThrow("去 /banks/demo/topics/5");
  });

  it("只练精选：格子与题目只有精选的那几道，位置是精选里的；大图上做得怎样仍按全部", async () => {
    api.getTopic.mockResolvedValue(data({ featuredCount: 3, practiceMarks: "yx-", next: { kind: "resume", context: { ...own, featuredOnly: true }, offset: 2 } }));
    const { text, html, links } = await page();
    expect(numbers(links).map((l) => [l.name, l.href.includes("&f=1")])).toEqual([["第 1 题，上次对", true], ["第 2 题，上次错", true], ["第 3 题，没做过，做到这里", true]]);
    expect(api.listQuestions).toHaveBeenLastCalledWith("demo", expect.objectContaining({ featured: true, anyTag: [5] }));
    expect(html).toMatch(/aria-pressed="true"[^>]*>精选 3 题</);
    expect(text).toContain("做过 10 / 20 题 还错着 8 题");
  });

  it("名字、说明、做到哪了；接着做、重做错的都照接口给的去，退出回这一页", async () => {
    const { text, links } = await page();
    expect(text).toContain("甲类 弱的 正确率 20% 做过 10 / 20 题 还错着 8 题 一句说明");
    expect(links.slice(0, 3)).toMatchObject([
      { name: "甲类", href: "/banks/demo/practice/topic#s1" },
      { name: "接着第 11 题", href: "/banks/demo/drill?m=domain&t=5&i=10&via=topic" },
      { name: "重做错的 8 题", href: "/banks/demo/drill?m=pick&t=5&st=wrong&via=topic" },
    ]);
    expect(text).toContain("占题库 2% 掌握 要补");
  });
  it("一格一道题，格数就是这个考点的题数；做到这里标在要接着做的那一格", async () => {
    const cells = numbers((await page()).links);
    expect(cells).toHaveLength(20);
    expect(cells[1].name).toBe("第 2 题，上次错");
    expect(cells[10].name).toBe("第 11 题，没做过，做到这里");
  });
  it("题多的分段：没写第几段就到要接着做的那一段，取题也从那里取", async () => {
    api.getTopic.mockResolvedValue(data({ topic: { ...weak, questionCount: 137, marks: "y".repeat(120) + "-".repeat(17) }, next: { kind: "resume", context: own, offset: 120 } }));
    const { links } = await page();
    expect(numbers(links)).toHaveLength(37);
    expect(api.listQuestions).toHaveBeenLastCalledWith("demo", expect.objectContaining({ anyTag: [5], offset: 100, limit: 100 }));
    expect(links.filter((l) => l.href.includes("?p=")).map((l) => [l.href, l.name, l.current])).toEqual([["/banks/demo/topics/5?p=1", "1 到 100", undefined], ["/banks/demo/topics/5?p=2", "101 到 137", "true"]]);
    expect(numbers((await page({ p: "1" })).links)).toHaveLength(100);
  });
  it("一题都没做：从第 1 题开始，没有正确率，也没有重做错的", async () => {
    api.getTopic.mockResolvedValue(data({ topic: { ...weak, seenCount: 0, wrongCount: 0, rate: undefined, level: 0, standing: "unseen", marks: "-".repeat(20) }, lastAt: undefined, next: { kind: "start", context: own, offset: 0 }, wrong: { count: 0, context: own } }));
    const { text, links } = await page();
    expect(text).toContain("20 题 一题都还没做");
    expect(text).not.toContain("正确率");
    expect(text).not.toContain("重做错的");
    expect(links[1]).toMatchObject({ name: "从第 1 题开始", href: "/banks/demo/drill?m=domain&t=5&via=topic" });
    expect(text).not.toContain("做到这里");
  });
  it("同类的其他考点、这里的术语：各去各的页；没有就不出现", async () => {
    const { links } = await page();
    expect(links.find((l) => l.name.startsWith("没做过的"))?.href).toBe("/banks/demo/topics/6");
    expect(links.find((l) => l.name.startsWith("乙"))?.href).toBe("/banks/demo/glossary/9");
    expect(links.find((l) => l.name === "全部 12 条")?.href).toBe(`/banks/demo/glossary?c=${encodeURIComponent("弱的")}`);
    api.getTopic.mockResolvedValue(data({ siblings: [], terms: [], termCount: 0 }));
    const { text } = await page();
    expect(text).not.toContain("同在");
    expect(text).not.toContain("这里的术语");
  });
  it("不认识的考点、不是数字的地址：找不到", async () => {
    const { ApiError } = await import("@/lib/api");
    api.getTopic.mockRejectedValue(new ApiError(404, "x"));
    await expect(page({}, "999")).rejects.toThrow("找不到");
    api.getTopic.mockClear();
    for (const bad of ["abc", "5x", "-1", "9".repeat(30)]) await expect(page({}, bad), bad).rejects.toThrow("找不到");
    expect(api.getTopic).not.toHaveBeenCalled();
  });
});

describe("一批题目", () => {
  const page = async (search: Record<string, string>) => renderPage(await SetPage(at(search)));
  beforeEach(() => {
    api.listAxisTags.mockResolvedValue([{ id: 1, type: "domain", value: "domain-1", name: "甲域", localized: true }, { id: 5, type: "topic", value: "弱的", name: "弱的", localized: true }, { id: 6, type: "topic", value: "另一个", name: "另一个", localized: true }]);
    api.listQuestionStatuses.mockResolvedValue({ total: 2, answered: 1, correct: 0, wrong: 1, firstUnseenOffset: 1, items: [{ id: 1, externalNo: 101, bookmarked: false, lastCorrect: false }, { id: 2, externalNo: 103, bookmarked: false }] });
    api.listQuestions.mockResolvedValue({ total: 2, items: [{ id: 1, externalNo: 101, stem: "甲题", tagIds: [1, 5], lastCorrect: false }, { id: 2, externalNo: 103, stem: "乙题", tagIds: [1, 5] }] });
  });

  it("从分组进来：格子写原来的题号，从没做过的接着做，退回分组", async () => {
    const { text, links } = await page({ m: "year", s: "", from: "101", to: "200", via: "year" });
    expect(links[0]).toMatchObject({ name: "分组", href: "/banks/demo/practice/year" });
    expect(links[1]).toMatchObject({ name: "接着做", href: "/banks/demo/drill?m=year&s=&from=101&to=200&i=1&via=set%3Ayear" });
    expect(links[3].name).toBe("第 103 题，没做过，做到这里");
    expect(text).toContain("甲题 #101 · 弱的 上次错");
  });
  it("旧地址：单个考点的列表转到它自己的页面；考纲域与几个考点一起的照旧", async () => {
    await expect(page({ m: "domain", t: "5" })).rejects.toThrow("去 /banks/demo/topics/5");
    expect((await page({ m: "domain", t: "1" })).text).toContain("甲域");
    expect((await page({ m: "domain", t: "5,6" })).text).toContain("弱的・另一个");
  });
});

describe("自选条件", () => {
  it("找考点：并过来的旧叫法也找得到，显示的是现在的名字", async () => {
    api.getBank.mockResolvedValue(bank);
    api.getMyPracticePool.mockResolvedValue({ featuredOnly: false, featuredCount: 0 });
    api.listAxisTags.mockResolvedValue([
      { id: 1, type: "topic", value: "ALB", name: "ALB", questionCount: 9, aliases: ["Application Load Balancer"] },
      { id: 2, type: "topic", value: "NLB", name: "NLB", questionCount: 5 },
      { id: 3, type: "domain", value: "1", name: "第一域", questionCount: 14 },
    ]);
    const page = await PickPage(at({}));
    const { options } = page.props.children.props.facets.topics;
    const found = (text: string) => optionsNamed(options, text).map((o) => o.label);
    expect(found(" application load ")).toEqual(["ALB"]);
    expect(found("lb")).toEqual(["ALB", "NLB"]);
    expect(found("")).toEqual(["ALB", "NLB"]);
    expect(found("没有的")).toEqual([]);
  });
});

describe("课与精选", () => {
  const featured = { featuredOnly: true, featuredCount: 15, questionCount: 200 };
  const withLessons = { ...bank, stats: { ...bank.stats, lessonCount: 2, featuredCount: 15 } };
  const inLesson = (key: string) => ({ mode: "domain" as const, tagIds: [1], lesson: key });
  const lessons: BankLessons = {
    practicePool: featured,
    domains: [{ number: 1, name: "甲域", tasks: [{ code: "1.1", name: "任务一", lessons: [
      { key: "a-lesson", title: "第一课", scope: "讲第一件事", services: ["S"], questionCount: 9, featuredCount: 3, answeredCount: 4, correctCount: 3, rate: 75, practice: { ...inLesson("a-lesson"), featuredOnly: true }, practiceCount: 3, practiceOffset: 2 },
      { key: "no-pick", title: "没有精选的课", scope: "讲第二件事", services: [], questionCount: 4, featuredCount: 0, answeredCount: 0, correctCount: 0, practice: inLesson("no-pick"), practiceCount: 4, practiceOffset: 0 },
      { key: "empty", title: "没有题的课", scope: "讲第三件事", services: [], questionCount: 0, featuredCount: 0, answeredCount: 0, correctCount: 0, practice: inLesson("empty"), practiceCount: 0, practiceOffset: 0 },
    ] }] }],
  };
  const slug = { params: Promise.resolve({ slug: "demo" }) };
  const pressed = (html: string) => [...html.matchAll(/<button[^>]*aria-pressed="(\w+)"[^>]*>(.*?)<\/button>/g)].map((m) => [m[2], m[1]]);
  beforeEach(() => {
    api.getBank.mockResolvedValue(withLessons);
    api.getMyPracticePool.mockResolvedValue(featured);
    api.getBankLessons.mockResolvedValue(lessons);
    api.summarizeQuestions.mockResolvedValue({ total: 200, answered: 0, correct: 0, wrong: 0 });
    api.listTopics.mockResolvedValue({ groups: [] });
    api.getMyRandomRounds.mockResolvedValue([]);
  });

  it("域 → 任务 → 课：几题、几道精选、做过几题、对多少；点课名从没做过的开始，出处是接口给的", async () => {
    const { html, text, links } = await renderPage(await LessonPage(slug));
    expect(text).toContain("甲域 任务一 3 课，13 题");
    for (const s of ["第一课 讲第一件事 9 题，精选 3 做过 4 题，对 75%", "没有精选的课 讲第二件事 4 题，精选 0 还没开始", "没有题的课 讲第三件事 还没有题"]) expect(text, s).toContain(s);
    expect(links.filter((l) => l.href.includes("/drill")).map((l) => l.href)).toEqual([
      "/banks/demo/drill?m=domain&t=1&l=a-lesson&f=1&i=2", "/banks/demo/drill?m=domain&t=1&l=no-pick",
    ]);
    for (const key of ["a-lesson", "no-pick", "empty"]) expect(html).toContain(`<li id="${key}"`);
  });
  it("没有课的题库：没有这一页，练法里也没有这一种，没有开关", async () => {
    api.getBank.mockResolvedValue(bank);
    api.getMyPracticePool.mockResolvedValue({ featuredOnly: false, featuredCount: 0, questionCount: 200 });
    api.getBankLessons.mockResolvedValue({ domains: [], practicePool: { featuredOnly: false, featuredCount: 0, questionCount: 200 } });
    await expect(LessonPage(slug)).rejects.toThrow("找不到");
    const { text, html } = await renderPage(await RandomPage(slug));
    expect(text).not.toMatch(/精选|课/);
    expect(pressed(html)).toEqual([]);
  });
  it("开关写着两边各几题、现在是哪一边；页头的数仍是整个题库的", async () => {
    const { text, html, links } = await renderPage(await RandomPage(slug));
    expect(pressed(html)).toEqual([["精选 15 题", "true"], ["全部 200 题", "false"]]);
    expect(text).toContain("练题 200 题 还没开始");
    expect(links.slice(0, 3).map((l) => l.name)).toEqual(["考点", "课", "考纲域"]);
  });
  it("随机：从精选里抽，不够抽的不列", async () => {
    const starts = async () => (await renderPage(await RandomPage(slug))).links.filter((l) => l.href.includes("start")).map((l) => l.href);
    expect(await starts()).toEqual(["/banks/demo/practice/random/start?n=10&f=1"]);
    api.getMyPracticePool.mockResolvedValue({ ...featured, featuredOnly: false });
    expect(await starts()).toEqual(["/banks/demo/practice/random/start?n=10", "/banks/demo/practice/random/start?n=20"]);
  });
  it("分组：一组里挑过精选的只给精选，一道都没有的照旧给全部", async () => {
    const two = [{ session: "", noFrom: 1, noTo: 100, questionCount: 100 }, { session: "", noFrom: 101, noTo: 200, questionCount: 100 }];
    api.getBank.mockResolvedValue({ ...withLessons, stats: { ...withLessons.stats, sessions: [{ ...two[0], noTo: 200, questionCount: 200 }] } });
    api.listQuestionStatuses.mockImplementation(async (_: string, p: { noFrom?: number; featured?: boolean }) => {
      const total = p.featured ? (p.noFrom === 1 ? 7 : 0) : 100;
      return { total, answered: 0, correct: 0, wrong: 0, items: [] };
    });
    const { text, links } = await renderPage(await YearPage(slug));
    expect(text).toContain("7 题，还没开始");
    const sets = links.filter((l) => l.href.includes("/drill")).map((l) => l.href);
    expect(sets.map((h) => h.includes("f=1"))).toEqual([true, false]);
  });
  it("一批题目：里面没有精选就换成全部的；一课的题目在按课练里", async () => {
    api.listAxisTags.mockResolvedValue([]);
    api.listQuestionStatuses.mockResolvedValue({ total: 0, answered: 0, correct: 0, wrong: 0, items: [] });
    await expect(SetPage(at({ m: "domain", t: "1,2", f: "1" }))).rejects.toThrow("去 /banks/demo/practice/set?m=domain&t=1%2C2");
    await expect(SetPage(at({ m: "domain", t: "1", l: "a-lesson" }))).rejects.toThrow("去 /banks/demo/practice/lesson#a-lesson");
  });
  it("只看一道题：收藏是另外现取的，⛔ 不用题目那一份里的", async () => {
    api.getQuestion.mockResolvedValue({ id: 1, externalNo: 31, bankSlug: "demo", stem: "题干", choices: [], claims: [], tags: [], terms: [], pickCount: 1, localized: true, sourceLocale: "zh", bookmarked: false,
      lessons: [{ key: "a-lesson", title: "第一课", main: true }, { key: "near", title: "沾边的", main: false }] });
    api.getMyQuestionState.mockResolvedValue({ bookmarked: true });
    const { html, links } = await renderPage(await QuestionPage({ params: Promise.resolve({ id: "1" }) }));
    expect(html).toMatch(/<button[^>]*aria-pressed="true"/);
    expect(links.filter((l) => l.href.includes("/lesson#")).map((l) => [l.name, l.href])).toEqual([["第一课 ，在新标签页打开", "/banks/demo/practice/lesson#a-lesson"], ["沾边的 ，在新标签页打开", "/banks/demo/practice/lesson#near"]]);
  });
});

describe("停用速查", () => {
  const status = (id: number, lastCorrect?: boolean) => ({ id, externalNo: id + 100, bookmarked: false, lastCorrect });
  const currency = (over: Partial<BankCurrency> = {}): BankCurrency => ({
    checkedOn: "2026-02-03",
    retired: [
      { key: "one", name: "甲服务", stage: "ended", endedOn: "2025-07-31", replacement: "乙服务", about: "甲是做什么的。", exam: { status: "listed", name: "考纲里的甲" },
        questions: [status(1, true), status(2, false)], practice: { mode: "pick", retiredItem: "one" }, sources: ["https://example.com/one"] },
      { key: "two", name: "丙服务", stage: "closed", closedOn: "2024-07-25", about: "丙是做什么的。", exam: { status: "not_listed" },
        questions: [status(2, false), status(3)], practice: { mode: "pick", retiredItem: "two" }, sources: ["https://example.com/two"] },
    ],
    renamed: [{ key: "r", kind: "renamed", oldName: "旧名", newName: "新名", questionCount: 27 }, { key: "s", kind: "superseded", oldName: "旧做法", newName: "新做法", note: "旧的还能用。", questionCount: 3 }],
    ...over,
  });
  const open = async (over?: Partial<BankCurrency>) => {
    api.getBankCurrency.mockResolvedValue(currency(over));
    return renderPage(await RetiredPage(at({})));
  };

  it("一样东西一条：状态与日期、是什么、现在用什么、考纲里还在不在、涉及的题", async () => {
    const { text, html } = await open();
    expect(text).toContain("停用速查 3 题"); // 一道题可能牵涉两样，只数一次
    expect(text).toMatch(/甲服务 已停 2025年7月31日停的 甲是做什么的。 现在用什么 乙服务 考纲里 还列着（考纲里的甲） 涉及的题 #101 #102/);
    expect(text).toMatch(/丙服务 不收新客 2024年7月25日起，老客还能用 丙是做什么的。 现在用什么 官方没给替代。 考纲里 没有/);
    expect(text).toContain("2026年2月3日核对过");
    expect(html).toContain('id="one"');
  });
  it("题能点开，念得出上次对错；能就练这一条的题；官方说明在新标签页", async () => {
    const { links } = await open();
    expect(links.find((l) => l.href === "/questions/1")?.name).toBe("第 101 题，上次对");
    expect(links.find((l) => l.href === "/questions/3")?.name).toBe("第 103 题，没做过");
    expect(links.find((l) => l.href === "/banks/demo/drill?m=pick&ret=one")?.name).toBe("就练这 2 题");
    expect(links.some((l) => l.href === "https://example.com/two")).toBe(true);
  });
  it("改名的与有新做法的分开列；一样都没有时那一节不出现", async () => {
    const { text } = await open();
    expect(text).toMatch(/只是改了名字的 .*旧名 新名 27 题 有了新做法的 .*旧做法 新做法 3 题 旧的还能用。/);
    expect((await open({ renamed: [] })).text).not.toMatch(/改了名字|新做法/);
  });
  it("没有停用的东西：没有这一页", async () => {
    await expect(open({ retired: [], renamed: [] })).rejects.toThrow("找不到");
  });
  it("练题页底部的入口：有停用的题才出现", async () => {
    api.summarizeQuestions.mockResolvedValue({ total: 200, answered: 0, correct: 0, wrong: 0 });
    api.listTopics.mockResolvedValue({ groups: [] });
    api.listQuestionStatuses.mockResolvedValue({ total: 1, answered: 0, correct: 0, wrong: 0, items: [{ ...status(1), retired: true }, { ...status(2), offset: 0 }] });
    const year = async () => renderPage(await YearPage({ params: Promise.resolve({ slug: "demo" }) }));
    expect((await year()).links.some((l) => l.href.includes("retired"))).toBe(false);
    api.getBank.mockResolvedValue({ ...bank, stats: { ...bank.stats, retiredCount: 29 } });
    const { text, links } = await year();
    expect(text).toContain("有 29 题要靠已经停用的服务才答得出");
    expect(links.find((l) => l.name === "看停用速查")?.href).toBe("/banks/demo/practice/retired");
    expect(api.listQuestionStatuses).toHaveBeenCalledWith("demo", expect.anything(), { withRetired: true });
  });
});

describe("书签", () => {
  const question = (id: number) => ({ id, externalNo: id, stem: `题干 ${id}`, tagIds: [1], lastCorrect: false, bookmarked: true });
  beforeEach(() => {
    api.resolveStudyBank.mockResolvedValue("demo");
    api.listBankTags.mockResolvedValue([{ id: 1, type: "topic", value: "甲", name: "甲", questionCount: 5 }]);
  });

  it("收藏了几题、几题上次做错，能整批做一遍，退出回书签", async () => {
    api.summarizeQuestions.mockResolvedValue({ total: 2, answered: 2, correct: 1, wrong: 1 });
    api.listQuestions.mockResolvedValue({ total: 2, items: [question(3), question(8)] });
    const { text, links } = await renderPage(await BookmarksPage());
    expect(text).toContain("书签 2 题 其中 1 题上次还是错的");
    expect(links[0]).toMatchObject({ name: "做这 2 题", href: "/banks/demo/drill?m=pick&st=bookmarked&via=bookmarks" });
    expect(links[1]).toMatchObject({ name: "只做错的 1 题", href: "/banks/demo/drill?m=pick&st=wrong&bk=1&via=bookmarks" });
    expect(links[3].href).toBe("/banks/demo/drill?m=pick&st=bookmarked&i=1&via=bookmarks");
    expect(links[2].name).toContain("甲");
  });
  it("停用的题照样在，标出来", async () => {
    api.summarizeQuestions.mockResolvedValue({ total: 2, answered: 2, correct: 1, wrong: 1 });
    api.listQuestions.mockResolvedValue({ total: 2, items: [question(3), { ...question(8), retired: true }] });
    const { links } = await renderPage(await BookmarksPage());
    const rows = links.filter((l) => l.href.includes("st=bookmarked") && !l.name.startsWith("做这"));
    expect(rows.map((l) => l.name.includes("停用"))).toEqual([false, true]);
  });
  it("没有上次做错的：不给「只做错的」", async () => {
    api.summarizeQuestions.mockResolvedValue({ total: 1, answered: 0, correct: 0, wrong: 0 });
    api.listQuestions.mockResolvedValue({ total: 1, items: [question(3)] });
    const { links } = await renderPage(await BookmarksPage());
    expect(links.filter((l) => l.name.includes("做"))[0].name).toBe("做这 1 题");
    expect(links.some((l) => l.name.startsWith("只做错的"))).toBe(false);
  });
  it("空的时候说怎么收藏，⛔ 不给「做一遍」", async () => {
    api.summarizeQuestions.mockResolvedValue({ total: 0, answered: 0, correct: 0, wrong: 0 });
    api.listQuestions.mockResolvedValue({ total: 0, items: [] });
    const { text, links } = await renderPage(await BookmarksPage());
    expect(text).toContain("做题时点「收藏」");
    expect(links.map((l) => l.name)).toEqual(["去做题"]);
  });
  it("还没选题库：回首页去选", async () => {
    api.resolveStudyBank.mockResolvedValue(undefined);
    await expect(BookmarksPage()).rejects.toThrow("去 /");
  });
});

describe("用语集", () => {
  const term = (id: number, slug: string, category: string, questionCount: number, lead = false) => ({ id, slug, names: { zh: slug }, category, lead, questionCount });
  const detail = { ...term(4, "乙", "VM Import/Export", 7), bankSlug: "demo", definition: { zh: "乙的释义" }, questions: [], practice: { mode: "domain", tagIds: [9], termId: 4 } };
  beforeEach(() => {
    api.listTerms.mockResolvedValue([term(3, "甲", "X", 9), term(4, "乙", "VM Import/Export", 7), term(5, "丙", "X", 1)]);
    api.getTerm.mockResolvedValue(detail);
    api.listBankTags.mockResolvedValue([]);
    api.listQuestions.mockResolvedValue({ total: 7, items: [{ id: 30, externalNo: 12, stem: "题干", tagIds: [] }] });
  });

  it("旧地址 /glossary/<id>：到用语集里打开它，停在它的分类", async () => {
    const open = (id: string) => TermPage({ params: Promise.resolve({ slug: "demo", id }) });
    await expect(open("4")).rejects.toThrow("去 /banks/demo/glossary?c=VM+Import%2FExport&term=4");
    api.getTerm.mockResolvedValue({ ...detail, bankSlug: "别的题库" });
    await expect(open("4")).rejects.toThrow("找不到");
  });
  it("第一屏：大类与字母的挑法、一张卡一个术语、点开的那个与练它的按钮", async () => {
    nav.search = "term=4";
    const { text, links } = await renderPage(await GlossaryPage(at({ term: "4" })));
    expect(text).toContain("用语集 3 条");
    expect(text).toContain("乙的释义");
    expect(text).toContain("在 7 道题里出现过");
    expect(links.find((l) => l.name === "练这 7 道题")?.href).toBe("/banks/demo/drill?m=domain&t=9&term=4");
    expect(links.find((l) => l.href === "/questions/30")).toBeDefined();
    expect(links.find((l) => l.current && l.href.includes("term="))?.name).toContain("乙");
  });
  it("挂不上考点的术语没有练的按钮", async () => {
    nav.search = "term=4";
    api.getTerm.mockResolvedValue({ ...detail, practice: undefined });
    const { text, links } = await renderPage(await GlossaryPage(at({ term: "4" })));
    expect(text).toContain("乙的释义");
    expect(links.some((l) => l.name.startsWith("练这"))).toBe(false);
  });
  it("没点开术语时不去取详情；卡上有释义的开头、考过几题；只考过一次的另起一段，⛔ 不折叠", async () => {
    nav.search = "";
    api.getTerm.mockClear();
    api.listTerms.mockResolvedValue([...[3, 4, 6, 7, 8].map((id) => ({ ...term(id, `词${id}`, "X", 9), brief: `开头${id}` })), term(5, "丙", "X", 1)]);
    const { text, links } = await renderPage(await GlossaryPage(at({})));
    expect(api.getTerm).not.toHaveBeenCalled();
    expect(links.find((l) => l.href.endsWith("term=3"))?.name).toBe("词3 X · 考过 9 题 开头3");
    expect(text).toMatch(/开头8 .*各只在 1 道题里出现过 丙/);
  });
  it("按大类、分类、字母挑都是地址；字母只列这一批里有的，点分类时字母清掉", async () => {
    nav.search = "f=Compute&i=E";
    api.getBank.mockResolvedValue({ ...bank, meta: { ...bank.meta, topicFamilies: [{ name: { en: "Compute", zh: "计算" }, topics: ["X"] }] } });
    api.listTerms.mockResolvedValue([{ ...term(3, "EC2", "X", 9), initial: "E" }, { ...term(4, "AMI", "X", 7), initial: "A" }, { ...term(5, "桶", "Y", 1), initial: "#" }]);
    const { text, links } = await renderPage(await GlossaryPage(at({ f: "Compute", i: "E" })));
    expect(links.filter((l) => l.current).map((l) => [l.name, l.href])).toEqual([
      ["计算 2", "/banks/demo/glossary?f=Compute"], ["计算全部 2", "/banks/demo/glossary?f=Compute"], ["E", "/banks/demo/glossary?f=Compute&i=E"],
    ]);
    expect(links.map((l) => l.name)).toContain("A");
    expect(links.map((l) => l.name)).not.toContain("#");
    expect(links.find((l) => l.name === "X 2")?.href).toBe("/banks/demo/glossary?c=X");
    expect(text).toContain("考过 9 题");
    expect(text).not.toContain("AMI");
  });
});

describe("地址里的编号写错了", () => {
  it("不是数字的术语、题目：找不到这一页，⛔ 不是「出错了」，也不去问接口", async () => {
    for (const id of ["abc", "1.5", "-3", "0", "9".repeat(20)]) {
      await expect(TermPage({ params: Promise.resolve({ slug: "demo", id }) }), id).rejects.toThrow("找不到");
      await expect(QuestionPage({ params: Promise.resolve({ id }) }), id).rejects.toThrow("找不到");
    }
    expect(api.getTerm).not.toHaveBeenCalledWith(NaN);
    expect(api.getQuestion).not.toHaveBeenCalled();
  });
});
