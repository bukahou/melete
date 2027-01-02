import { createElement, type ReactNode } from "react";
import { describe, expect, it, vi } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import { NextIntlClientProvider } from "next-intl";
import ja from "../../messages/ja.json";
import zh from "../../messages/zh.json";
import type { AnswerClaim, Choice, QuestionCurrency } from "../../lib/claims";
import { quizActions, type QuizNav, type SaveState } from "../../lib/quiz/actions";
import { RenamedQuestionNotice, RetiredQuestionNotice } from "../currency/QuestionNotice";
import { OptionReview } from "./Options";
import { QuestionTerms, TopicChips } from "./QuestionMentions";
import { Quiz } from "./Quiz";
import { QuizDock } from "./QuizDock";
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

describe("底部那一条", () => {
  const nav: QuizNav = { prevHref: "/prev", skipHref: "/skip", shrinking: false, last: false };
  const progress = { label: "第 1–100 题", at: 43, of: 100 };
  const footer = (save: SaveState, { pickCount = 1, picked = 0 } = {}) =>
    show(<QuizDock progress={progress} actions={quizActions({ nav, save, revealed: save !== "idle", pickCount, picked })} prevHref={nav.prevHref}
                     keys={save === "idle" ? { first: "A", last: "D" } : undefined} onConfirm={() => {}} />);

  it("单选没作答：上一题、跳过、怎么按键；没有实底按钮", () => {
    const { text, html } = footer("idle");
    expect(text).toBe("第 1–100 题 43 / 100 按 A 到 D 作答 跳过，不记录");
    expect(html).toMatch(/<a href="\/prev"[^>]*aria-label="上一题"/);
    expect(html).not.toContain('class="btn"');
  });

  it("做到第几题读屏也听得到", () => {
    expect(footer("idle").html).toMatch(/role="progressbar" aria-label="第 43 题，共 100 题"[^>]*><span style="width:43%"/);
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
  it("术语去查、考点去练，都在新标签页打开；没有术语就整块不出现", () => {
    expect(show(<QuestionTerms slug="demo" terms={[{ id: 5, name: "某术语", localized: true }]} />).html).toContain('href="/banks/demo/glossary/5" target="_blank"');
    expect(show(<QuestionTerms slug="demo" terms={[]} />).html).toBe("");
    expect(show(<TopicChips topics={[{ id: 7, name: "某考点", href: "/练" }]} />).html).toContain('href="/练" target="_blank"');
  });
});

const currency: QuestionCurrency = {
  retired: [{ key: "old", name: "旧服务", stage: "ended", endedOn: "2025-07-31", replacement: "新服务的某功能" }],
  renamed: [{ key: "a", kind: "renamed", oldName: "旧名", newName: "新名" }, { key: "b", kind: "superseded", oldName: "旧做法", newName: "新做法", note: "旧的还在。" }],
};

describe("停用与改名的说明", () => {
  const notice = (over: Partial<QuestionCurrency["retired"][number]>, revealed = true, locale?: "ja") =>
    show(<RetiredQuestionNotice slug="demo" items={[{ ...currency.retired[0], ...over }]} revealed={revealed} />, locale);

  it("揭晓后：是哪个、哪天停的、现在用什么，能去停用速查里的那一条", () => {
    const { text, html } = notice({});
    expect(text).toContain("这道题停用了 旧服务 已经在2025年7月31日停了。 现在：新服务的某功能");
    expect(html).toContain('href="/banks/demo/practice/retired#old" target="_blank"');
  });
  it("三种状态各说各的；哪天停的、替代是什么官方没写就照实说", () => {
    expect(notice({ stage: "closed", closedOn: "2024-07-25", endedOn: undefined }).text).toContain("旧服务 从2024年7月25日起不收新客。");
    expect(notice({ stage: "ending", endedOn: "2027-03-31" }).text).toContain("旧服务 到2027年3月31日就停。");
    expect(notice({ endedOn: undefined, replacement: undefined }).text).toContain("旧服务 已经停了。 官方没给替代。");
    expect(notice({}, true, "ja").text).toContain("旧服务 は2025年7月31日に終了しました。");
  });
  it("⛔ 作答之前只说停用了，不说是哪个、现在用什么", () => {
    const { text, html } = notice({}, false);
    expect(text).toContain("这道题停用了");
    for (const hint of ["旧服务", "新服务", "2025"]) expect(text).not.toContain(hint);
    expect(html).not.toContain("#old");
  });
  it("改名的说现在叫什么；有新做法的说旧的还能用", () => {
    const { text } = show(<RenamedQuestionNotice items={currency.renamed} />);
    expect(text).toContain("题目里的 旧名，现在叫 新名 。");
    expect(text).toContain("题目里的 旧做法 是旧做法，还能用；AWS 现在推荐 新做法 。 旧的还在。");
  });
  it("没有标记的题什么都不出现", () => {
    expect(show(<><RetiredQuestionNotice slug="demo" items={[]} revealed /><RenamedQuestionNotice items={[]} /></>).html).toBe("");
  });
});

describe("作答之前", () => {
  const question = {
    currency,
    id: 1, lang: "ja", stem: "问题", choices, pickCount: 1, claims: [claim("ai_verdict", "B")], reference: { answer: "B", source: "ai_verdict" as const },
    terms: [{ id: 5, name: "某术语", localized: true }], topics: [{ id: 7, name: "某考点", href: "/练", cover: { motif: "", hue: 123, seed: 1 } }],
  };
  const quiz = show(<Quiz slug="demo" question={question} context={{ mode: "year", session: "" }} nav={{ shrinking: false, last: false, skipHref: "/skip" }} exit="/list"
    progress={{ label: "第 1–100 题", at: 1, of: 100 }} round={{ index: 0, done: 0, left: 100 }} externalNo={9} />);

  it("⛔ 考点、术语、答案、各方说法都还不给，连考点的颜色也不给", () => {
    for (const hint of ["某考点", "某术语", "答案", "AI", "旧服务", "新服务", "新名", "新做法"]) expect(quiz.text).not.toContain(hint);
    expect(quiz.html).not.toContain("123");
  });

  it("停用的题在题干前说一声", () => expect(quiz.text).toMatch(/这道题停用了 .*问题/));

  it("能退出；题干与选项标明是哪种语言", () => {
    expect(quiz.html).toMatch(/<a href="\/list"[^>]*aria-label="退出"/);
    expect([...quiz.html.matchAll(/lang="ja"/g)]).toHaveLength(1 + choices.length);
  });
});
