import { describe, expect, it } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import { createTranslator } from "next-intl";
import ja from "../messages/ja.json";
import zh from "../messages/zh.json";
import type { Progress } from "../lib/claims";
import { HistoryOverall } from "./HistoryOverall";

const messages = { zh, ja };
const progress = (over: Partial<Progress>): Progress => ({
  bankSlug: "demo", questionCount: 200, seenCount: 120, unseenCount: 80, correctCount: 90, wrongCount: 30, unsureCount: 0,
  attemptCount: 345, attemptCorrectCount: 200, dueCount: 0,
  recent: { windowDays: 7, attemptCount: 40, rate: 60 },
  estimate: { rate: 68, remaining: 0, change: { days: 14, points: 15 } },
  passGrade: { grade: "C", remaining: 0, passRate: 72, safetyRate: 82, next: { line: "pass", points: 4 }, bands: [] },
  ...over,
});

function render(p: Progress, locale: "zh" | "ja" = "zh") {
  const of = (namespace: "history" | "dash") => createTranslator({ locale, messages: messages[locale], namespace }) as never;
  const html = renderToStaticMarkup(<HistoryOverall t={of("history")} home={of("dash")} progress={p} examQuestions={65} />);
  return { html, text: html.replace(/<[^>]+>/g, " ").replace(/\s+/g, " ").trim() };
}

describe("学习履历 · 全体", () => {
  it("与首页同一个数、同一条横条", () => {
    const { text, html } = render(progress({}));
    expect(text).toContain("约 68 %");
    expect(text).toContain("离合格线还差 4 个点");
    expect(html).toContain('aria-label="预计 68%；合格线 72%，安全线 82%"');
  });

  it("数字只留已答与总解答数，⛔ 不再出现按掌握率、练习正确率算的百分比", () => {
    const { text } = render(progress({}));
    expect(text).toMatch(/已答 120 \/ 200/);
    expect(text).toMatch(/总解答数 345/);
    expect(text).not.toContain("练习正确率");
    expect(text).not.toMatch(/75|58/); // 90 / 120 与 200 / 345
  });

  it("说明下面各行的掌握率是另一种算法", () => {
    expect(render(progress({})).text).toContain("掌握率只看每题最近一次的对错");
    expect(render(progress({}), "ja").text).toContain("習得率");
  });

  it("题不够、没有合格线时也照首页的说法", () => {
    const few = { remaining: 53 };
    expect(render(progress({ estimate: few, passGrade: { remaining: 53, passRate: 72, safetyRate: 82, bands: [] } })).text)
      .toContain("再做 53 题后开始估计");
    expect(render(progress({ estimate: { rate: 58, remaining: 0 }, passGrade: undefined })).text).toContain("没有官方合格线");
  });
});
