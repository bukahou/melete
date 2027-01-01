import { createElement, type ReactNode } from "react";
import { describe, expect, it, vi } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import { NextIntlClientProvider } from "next-intl";
import ja from "../../messages/ja.json";
import zh from "../../messages/zh.json";
import type { AnswerClaim, Choice } from "../../lib/claims";
import { quizActions, type QuizNav, type SaveState } from "../../lib/quiz/actions";
import { OptionReview } from "./Options";
import { QuestionTopics } from "./QuestionTopics";
import { QuizFooter } from "./QuizFooter";
import { RoundPanel } from "./RoundPanel";
import { SaveNotice } from "./SaveNotice";
import { SayTable } from "./SayTable";
import { Verdict } from "./Verdict";

// 各部件自己的样子。比读得到的字与链接，⛔ 不比样式类名；点下去会怎样在 lib/quiz 的测试里。
vi.mock("next/link", () => ({ default: (props: { children?: ReactNode }) => createElement("a", props) }));

const messages = { zh, ja };
function show(node: ReactNode, locale: "zh" | "ja" = "zh") {
  const html = renderToStaticMarkup(<NextIntlClientProvider locale={locale} messages={messages[locale]} timeZone="UTC">{node}</NextIntlClientProvider>);
  return { html, text: html.replace(/<[^>]+>/g, " ").replace(/\s+/g, " ").trim() };
}

const choices: Choice[] = ["A", "B", "C", "D"].map((label) => ({ label, body: `选项${label}` }));
const claim = (source: AnswerClaim["source"], answer: string, over: Partial<AnswerClaim> = {}): AnswerClaim => ({ source, answer, ...over });

describe("三方说法", () => {
  const say = (claims: AnswerClaim[], locale?: "ja") => show(<SayTable claims={claims} choices={choices} />, locale).text;

  it("不一样：说清谁是什么", () => {
    const text = say([claim("bank_label", "A"), claim("community_vote", "B", { meta: { distribution: { B: 86 } } }), claim("ai_verdict", "B")]);
    expect(text).toContain("三方说法不一样");
    expect(text).toMatch(/题库是 A，社区和\s?AI\s?是 B/);
    expect(text).toContain("86%");
  });

  it("都一样", () => {
    expect(say([claim("bank_label", "B"), claim("community_vote", "B"), claim("ai_verdict", "B")])).toContain("三方答案一致 都是 B，可以放心记");
  });

  it("有几方说几方，⛔ 两方不叫三方", () => {
    const text = say([claim("bank_label", "AC"), claim("ai_verdict", "AC")]);
    expect(text).toContain("两方答案一致 都是 A、C");
    expect(text).not.toContain("三方");
    const split = say([claim("bank_label", "A"), claim("ai_verdict", "B")]);
    expect(split).toContain("两方说法不一样");
    expect(split).not.toContain("三方");
  });

  it("只有一方：⛔ 不说一致，也不说三方", () => {
    const text = say([claim("ai_verdict", "D")]);
    expect(text).toContain("只有AI给了答案");
    expect(text).not.toMatch(/一致|三方/);
  });

  it("一方都没有：照实说，没有表", () => {
    const { text, html } = show(<SayTable claims={[]} choices={choices} />);
    expect(text).toContain("没有人给过答案");
    expect(html).not.toContain("<table");
  });

  it("日文", () => {
    expect(say([claim("bank_label", "A"), claim("ai_verdict", "B")], "ja")).toContain("2 者の見解が割れています 問題集は A、AIは B");
  });
});

describe("题目上方那一行", () => {
  const line = (over: Partial<Parameters<typeof Verdict>[0]>) =>
    show(<Verdict revealed pickCount={1} chosen="A" reference={{ answer: "A", source: "ai_verdict" }} disputed={false} {...over} />);

  it("揭晓前写单选、多选，揭晓后写对错；读屏都听得到", () => {
    expect(line({ revealed: false }).text).toBe("单选");
    expect(line({ revealed: false, pickCount: 2 }).text).toBe("多选，选 2 个");
    expect(line({}).text).toBe("答对了 答案是 A");
    expect(line({ chosen: "BD", reference: { answer: "AC", source: "bank_label" } }).text).toBe("答错了，正确答案是 A、C 你选了 B、D");
    for (const revealed of [true, false]) expect(line({ revealed }).html).toContain('role="status"');
  });

  it("各方说法不一样时，说清对错按谁的算", () => {
    expect(line({ disputed: true }).text).toContain("对错按AI的算");
    expect(line({}).text).not.toContain("按");
  });

  it("没有参考答案：不说对也不说错", () => {
    const { text } = line({ reference: null });
    expect(text).toContain("这道题没有参考答案 你选了 A");
    expect(text).not.toMatch(/答对了|答错了/);
  });
});

describe("揭晓后的选项", () => {
  const noted = choices.map((c) => ({ ...c, explanation: { source: "ai" as const, locale: "zh", body: `点评${c.label}`, localized: c.label !== "D" } }));

  it("每项下面是它自己的点评，对错写成字", () => {
    const { text } = show(<OptionReview choices={noted} answer="B" picked="A" />);
    expect(text).toMatch(/A 选项A 你选的 点评A B 选项B 正确 点评B C 选项C 点评C/);
    expect(show(<OptionReview choices={choices} answer="B" picked="B" />).text).toContain("选项B 正确，你选了");
  });

  it("有一条点评不是请求的语言就注明", () => {
    expect(show(<OptionReview choices={noted} answer="B" />).text).toContain("还没有这个语言的版本");
    expect(show(<OptionReview choices={noted.slice(0, 3)} answer="B" />).text).not.toContain("还没有这个语言的版本");
  });

  it("没有参考答案：只标自己选的", () => {
    const { text } = show(<OptionReview choices={choices} picked="C" />);
    expect(text).toContain("选项C 你选的");
    expect(text).not.toContain("正确");
  });
});

describe("底部操作条", () => {
  const nav: QuizNav = { prevHref: "/prev", skipHref: "/skip", shrinking: false, last: false };
  const footer = (save: SaveState, { pickCount = 1, picked = 0 } = {}) =>
    show(<QuizFooter actions={quizActions({ nav, save, revealed: save !== "idle", pickCount, picked })} prevHref={nav.prevHref}
                     keys={save === "idle" ? { first: "A", last: "D" } : undefined} onConfirm={() => {}} />);

  it("单选没作答：上一题、跳过、怎么按键；没有实底按钮", () => {
    const { text, html } = footer("idle");
    expect(text).toBe("上一题 跳过，不记录 按 A 到 D 作答");
    expect(html).not.toContain('class="btn"');
  });

  it("多选没选够：按钮点不了，说还差几个", () => {
    expect(footer("idle", { pickCount: 3, picked: 1 }).html).toMatch(/<button[^>]*disabled=""[^>]*>还差 2 个/);
    expect(footer("idle", { pickCount: 3, picked: 3 }).html).toMatch(/<button type="button" class="btn">确认答案/);
  });

  it("记上了：实底的「下一题」，跳过不见了", () => {
    const { text, html } = footer("saved");
    expect(html).toMatch(/<a href="\/skip" class="btn"[^>]*>下一题/);
    expect(text).not.toContain("跳过");
  });

  it("没记上：只有不起眼的「跳过」，⛔ 没有「下一题」", () => {
    const { text, html } = footer("failed");
    expect(text).toContain("跳过，不记录");
    expect(text).not.toContain("下一题");
    expect(html).not.toContain('class="btn"');
  });
});

describe("没记上要说出来", () => {
  const notice = (save: SaveState) => show(<SaveNotice save={save} retry={() => {}} />);

  it("失败可以再试；登录过期要重新登录，⛔ 不给「再试」", () => {
    expect(notice("failed").text).toContain("再试一次");
    expect(notice("expired").html).toContain('href="/auth/login"');
    expect(notice("expired").text).not.toContain("再试");
    for (const save of ["failed", "expired"] as const) expect(notice(save).html).toContain('role="alert"');
  });

  it("记上了、正在记：什么都不显示", () => {
    for (const save of ["idle", "saving", "saved"] as const) expect(notice(save).html).toBe("");
  });
});

describe("这一轮", () => {
  const panel = (n: number, withCells = true) => show(
    <RoundPanel label="随机一轮" index={1} done={0} left={n} round={{ total: n, answered: 2, correct: 1, wrong: 1, ...(withCells ? { cells: Array.from({ length: n }, (_, i) => (i === 0 ? true : i === 1 ? false : null)) } : {}) }} />);

  it("20 题以内写编号，再多只画格子", () => {
    expect(panel(20).text).toBe(`这一轮 随机一轮，20 题里做过 2 题，上次对 1 题 ${Array.from({ length: 20 }, (_, i) => i + 1).join(" ")}`);
    const many = panel(21);
    expect(many.text).toBe("这一轮 随机一轮，21 题里做过 2 题，上次对 1 题");
    expect([...many.html.matchAll(/<i /g)]).toHaveLength(21);
  });

  it("画不下时只写做了几题", () => {
    expect(panel(300, false).text).toBe("这一轮 随机一轮，300 题里做过 2 题");
  });

  it("会缩短的集合：说这一轮做了几题、还剩几题", () => {
    expect(show(<RoundPanel label="错题" index={0} done={3} left={57} />).text).toBe("这一轮 错题，这一轮做完 3 题，还剩 57 题");
  });
});

describe("这题考的", () => {
  it("术语去查、考点去练，都在新标签页打开；两样都没有就整段不出现", () => {
    const { html } = show(<QuestionTopics slug="demo" terms={[{ id: 5, name: "某术语", localized: true }]} topics={[{ id: 7, name: "某考点", href: "/练" }]} />);
    expect(html).toContain('href="/banks/demo/glossary/5" target="_blank"');
    expect(html).toContain('href="/练" target="_blank"');
    expect(show(<QuestionTopics slug="demo" terms={[]} topics={[]} />).html).toBe("");
  });
});
