import { createElement, type ReactNode } from "react";
import { describe, expect, it, vi } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import { createTranslator } from "next-intl";
import ja from "../../messages/ja.json";
import zh from "../../messages/zh.json";
import type { Activity, BankDetail, Progress, TopicMap as TopicMapData, TopicMapTopic } from "../../lib/claims";
import { studyGroups } from "../../lib/studyGroups";
import { DomainProgress } from "./DomainProgress";
import { Headline } from "./Headline";
import { RecentActivity } from "./RecentActivity";
import { StartButton } from "./StartButton";
import { TopicMap } from "./TopicMap";
import { WeakestTopics } from "./WeakestTopics";

// 比界面上读得到的字、链接去哪、线和针的位置，⛔ 不比样式类名。
vi.mock("next/link", () => ({
  default: ({ prefetch: _, ...props }: { prefetch?: boolean; children?: ReactNode }) => createElement("a", props),
}));

type Lang = "zh" | "ja";
const messages = { zh, ja };
const translator = (locale: Lang = "zh") => createTranslator({ locale, messages: messages[locale], namespace: "home" }) as never;

function show(node: ReactNode) {
  const html = renderToStaticMarkup(node);
  return {
    html,
    text: html.replace(/<br\/?>/g, "").replace(/<[^>]+>/g, " ").replace(/\s+/g, " ").trim(),
    hrefs: [...html.matchAll(/href="([^"]*)"/g)].map((m) => m[1].replaceAll("&amp;", "&")),
    label: /role="img" aria-label="([^"]*)"/.exec(html)?.[1],
  };
}

type Estimate = Progress["estimate"];
type PassGrade = NonNullable<Progress["passGrade"]>;
const passGrade = (over: Partial<PassGrade>): PassGrade => ({ remaining: 0, passRate: 72, safetyRate: 82, bands: [], ...over });
const headline = (estimate: Estimate, pg?: PassGrade, locale: Lang = "zh") =>
  show(<Headline t={translator(locale)} estimate={estimate} passGrade={pg} action={<i>按钮</i>} />);

describe("首页 · 标题那句话", () => {
  it("题还不够：不给数，说还差几题；有线没有针", () => {
    const { text, label, html } = headline({ remaining: 53 }, passGrade({ remaining: 53 }));
    expect(text).toContain("再做 53 题");
    expect(text).toContain("离合格线还有多远");
    expect(text).not.toContain("%");
    expect(label).toBe("还没有预计；合格线 72%，安全线 82%");
    expect(html).not.toContain("<svg");
  });

  it("离得远", () => {
    const { text, label } = headline({ rate: 46, remaining: 0 }, passGrade({ grade: "D", next: { line: "pass", points: 26 } }));
    expect(text).toMatch(/预计能答对 46% ，离合格线还差 26 点，先打基础/);
    expect(label).toBe("预计 46%；合格线 72%，安全线 82%");
  });

  it("差一点", () => {
    const { text } = headline({ rate: 69, remaining: 0 }, passGrade({ grade: "C", next: { line: "pass", points: 3 } }));
    expect(text).toMatch(/预计能答对 69% ，离合格线还差 3 点。/);
    expect(text).not.toContain("先打基础");
  });

  it("过线不稳：说的是离安全线差几点", () => {
    const { text } = headline({ rate: 75, remaining: 0 }, passGrade({ grade: "B", next: { line: "safety", points: 7 } }));
    expect(text).toContain("过了合格线但还不稳，离安全线差 7 点");
  });

  it("稳：没有「还差」", () => {
    const { text } = headline({ rate: 88, remaining: 0 }, passGrade({ grade: "A" }));
    expect(text).toContain("过了安全线");
    expect(text).not.toContain("差");
  });

  it("题库没有合格线：给预计，不说过不过，尺上没有线", () => {
    const { text, label, html } = headline({ rate: 58, remaining: 0 });
    expect(text).toMatch(/预计能答对 58% 。这个题库没有官方合格线/);
    expect(label).toBe("预计 58%；这个题库没有合格线");
    expect(text).not.toContain("安全");
    expect(html).toContain("left:58%"); // 针照样有
    expect(headline({ remaining: 9 }).text).toContain("再做 9 题");
  });

  it("差几点、在哪一档照接口说，⛔ 不自己用预计去减去比", () => {
    // 故意给对不上的数：界面必须原样照说
    const { text } = headline({ rate: 69, remaining: 0 }, passGrade({ grade: "B", next: { line: "safety", points: 4 } }));
    expect(text).toContain("离安全线差 4 点");
  });

  it("线与针的位置就是接口给的百分比", () => {
    const { html } = headline({ rate: 61, remaining: 0 }, passGrade({ grade: "C", passRate: 60, safetyRate: 70, next: { line: "safety", points: 9 } }));
    for (const at of ["left:61%", "left:60%", "left:70%"]) expect(html).toContain(at);
  });

  it("日文", () => {
    const { text, label } = headline({ rate: 69, remaining: 0 }, passGrade({ grade: "C", next: { line: "pass", points: 3 } }), "ja");
    expect(text).toMatch(/予想正答率は 69% 。合格ラインまであと 3 ポイント/);
    expect(label).toBe("予想 69%。合格ライン 72%、安全ライン 82%");
  });
});

const progress = { seenCount: 742, unseenCount: 276 } as Progress;
const bank = (over: Partial<BankDetail["stats"]>, groupSize?: number) =>
  ({ meta: { groupSize }, stats: { questionCount: 0, enrichedCount: 0, contestedCount: 0, ...over } }) as BankDetail;

describe("首页 · 继续上次 / 开始做题", () => {
  const first = studyGroups(bank({ sessions: [{ session: "", questionCount: 200, noFrom: 1, noTo: 250 }] }))[0];
  const button = (over: Partial<Parameters<typeof StartButton>[0]>) =>
    show(<StartButton t={translator()} slug="demo" progress={progress} first={first} firstLabel="第 1–100 题" {...over} />);

  it("有记录：接着接口给的那一组、那一题", () => {
    const { text, hrefs } = button({ cursor: { context: { mode: "year", session: "", noFrom: 101, noTo: 200 }, offset: 42, total: 100, finished: false, lastAt: "" } });
    expect(text).toBe("继续上次 做过 742 题，还有 276 题");
    expect(hrefs).toEqual(["/banks/demo/drill?m=year&s=&from=101&to=200&i=42&via=home"]);
  });

  it("那一组做完了：去看小结", () => {
    const { text, hrefs } = button({ cursor: { context: { mode: "year", session: "", noFrom: 1, noTo: 100 }, offset: 100, total: 100, finished: true, lastAt: "" } });
    expect(text).toContain("看小结");
    expect(hrefs[0]).toContain("i=100");
  });

  it("没有记录：从第一组开始", () => {
    const { text, hrefs } = button({});
    expect(text).toBe("开始做题 从第 1–100 题开始");
    expect(hrefs).toEqual(["/banks/demo/drill?m=year&s=&from=1&to=100&via=home"]);
  });
});

describe("题库怎么分组", () => {
  it("只有一套的按题号每 N 题一组，最后一组到最大的题号为止", () => {
    const groups = studyGroups(bank({ sessions: [{ session: "", questionCount: 240, noFrom: 1, noTo: 250 }] }));
    expect(groups.map((g) => [g.ctx.noFrom, g.ctx.noTo])).toEqual([[1, 100], [101, 200], [201, 250]]);
  });

  it("有卷子的按卷子；一套都没有就没有组", () => {
    const sessions = ["a", "b"].map((session) => ({ session, questionCount: 5, noFrom: 1, noTo: 5 }));
    expect(studyGroups(bank({ sessions })).map((g) => g.ctx.session)).toEqual(["a", "b"]);
    expect(studyGroups(bank({ sessions: [] }))).toEqual([]);
  });
});

const topic = (over: Partial<TopicMapTopic>): TopicMapTopic =>
  ({ tagIds: [1], name: "甲", localized: true, merged: false, questionCount: 50, seenCount: 0, wrongCount: 0, level: 0, ...over });
const map = (over: Partial<TopicMapData> = {}): TopicMapData => ({
  bankSlug: "demo",
  groups: [
    { name: "第一类", localized: true, topics: [topic({ tagIds: [7], name: "Long Service Name", shortName: "LSN", seenCount: 30, wrongCount: 12, level: 2 }), topic({ tagIds: [8] })] },
    { name: "其他", localized: true, topics: [topic({ tagIds: [9, 10], name: "其他", merged: true, questionCount: 20 })] },
  ],
  weakest: { basis: "mistakes", topics: [topic({ tagIds: [7], name: "Long Service Name", seenCount: 30, wrongCount: 12, level: 2 })] },
  domains: [], ...over,
});

describe("首页 · 知识地图", () => {
  const { html, hrefs } = show(<TopicMap t={translator()} slug="demo" map={map()} />);
  const labels = [...html.matchAll(/<a [^>]*aria-label="([^"]*)"/g)].map((m) => m[1]);

  it("每一格都读得到全名与数字，放不放得下字都一样", () => {
    expect(labels).toEqual([
      "Long Service Name，共 50 题，做过 30 题，还错 12 题，先补第 1",
      "甲，共 50 题，还没做过",
      "其他，共 20 题，还没做过",
    ]);
  });

  it("点一格去练那个考点；并成一格的带上里面全部考点", () => {
    expect(hrefs).toEqual(["/banks/demo/practice/set?m=domain&t=7&via=home", "/banks/demo/practice/set?m=domain&t=8&via=home", "/banks/demo/practice/set?m=domain&t=9%2C10&via=home"]);
  });

  it("三套位置都写好了，浏览器不用等脚本", () => {
    for (const fit of ["narrow", "medium", "wide"]) {
      expect(html).toContain(`--height-${fit}:`);
      expect([...html.matchAll(new RegExp(`--${fit}:`, "g"))]).toHaveLength(2 + 3); // 两个大类的名字 + 三格
    }
  });

  it("凭题数挑出来的那几块不在地图上标名次", () => {
    expect(show(<TopicMap t={translator()} slug="demo" map={map({ weakest: { basis: "size", topics: map().weakest.topics } })} />).html).not.toContain("先补第");
  });
});

describe("首页 · 先补哪几块", () => {
  it("有错题：重做那个考点的错题", () => {
    const { text, hrefs } = show(<WeakestTopics t={translator()} slug="demo" weakest={map().weakest} />);
    expect(text).toContain("先补这一块");
    expect(text).toContain("做过 30 题，还错 12");
    expect(hrefs).toEqual(["/banks/demo/drill?m=pick&t=7&st=wrong&via=home"]);
  });

  it("刚开始：给题最多的，去练，⛔ 不说重做错题", () => {
    const topics = [1, 2, 3].map((id) => topic({ tagIds: [id], name: `考点${id}` }));
    const { text, hrefs } = show(<WeakestTopics t={translator()} slug="demo" weakest={{ basis: "size", topics }} />);
    expect(text).toContain("这三块题最多");
    expect(text).not.toContain("错");
    expect(hrefs[0]).toBe("/banks/demo/drill?m=domain&t=1&via=home");
  });

  it("一块都没有就整段不出现", () => {
    expect(show(<WeakestTopics t={translator()} slug="demo" weakest={{ basis: "size", topics: [] }} />).html).toBe("");
  });
});

describe("首页 · 最近练了多少", () => {
  const activity = (counts: number[]): Activity => ({
    range: "30d", bucket: "day", timezone: "Asia/Tokyo",
    total: { attemptCount: counts.reduce((a, b) => a + b, 0), correctCount: 0, wrongCount: 0 },
    buckets: counts.map((attemptCount, i) => ({ date: `2026-12-0${i + 1}`, endDate: `2026-12-0${i + 1}`, attemptCount, correctCount: 0, wrongCount: 0 })),
  });

  it("写的是作答次数，⛔ 不写成题数", () => {
    const { text, label } = show(<RecentActivity t={translator()} locale="zh" activity={activity([0, 4, 10, 2])} lately={activity([10, 2])} />);
    expect(text).toContain("最近 4 天答了 16 次");
    expect(text).toContain("12月1日 近 2 天 12 次");
    expect(text).not.toContain("题");
    expect(label).toContain("最多的一天 10 次");
  });

  it("一次都没做过", () => {
    expect(show(<RecentActivity t={translator()} locale="ja" activity={activity([0, 0])} lately={activity([0])} />).text).toBeTruthy();
    expect(show(<RecentActivity t={translator()} locale="zh" activity={activity([0, 0])} lately={activity([0])} />).text).toContain("最近 2 天还没做题");
  });
});

describe("首页 · 考纲域", () => {
  it("名字与数照接口给的；题库没有考纲域就不出现", () => {
    const domains = [{ tagId: 1, name: "第一域", localized: true, questionCount: 200, seenCount: 50 }];
    const { text, html } = show(<DomainProgress t={translator()} label="考纲域" domains={domains} />);
    expect(text).toBe("1 个考纲域做了多少 第一域 50 / 200");
    expect(html).toContain("width:25%");
    expect(show(<DomainProgress t={translator()} label="考纲域" domains={[]} />).html).toBe("");
  });
});
