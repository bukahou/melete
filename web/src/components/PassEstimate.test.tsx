import { describe, expect, it } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import { createTranslator } from "next-intl";
import ja from "../messages/ja.json";
import zh from "../messages/zh.json";
import type { Progress } from "../lib/claims";
import { PassEstimate } from "./PassEstimate";

// 「合格判定」卡的六种状态。比的是界面上读得到的文字与横条位置，⛔ 不比样式类名。
type Estimate = Progress["estimate"];
type PassGrade = NonNullable<Progress["passGrade"]>;

const messages = { zh, ja };
const passGrade = (over: Partial<PassGrade>): PassGrade => ({ remaining: 0, passRate: 72, safetyRate: 82, bands: [], ...over });

function render(estimate: Estimate, pg?: PassGrade, { locale = "zh", examQuestions = 65 }: { locale?: "zh" | "ja"; examQuestions?: number } = {}) {
  const t = createTranslator({ locale, messages: messages[locale], namespace: "dash" });
  const html = renderToStaticMarkup(
    <PassEstimate t={t as never} estimate={estimate} passGrade={pg} examQuestions={examQuestions} />,
  );
  return {
    html,
    text: html.replace(/<[^>]+>/g, " ").replace(/\s+/g, " ").trim(),
    ruler: /role="img" aria-label="([^"]*)"/.exec(html)?.[1],
  };
}

describe("合格判定卡", () => {
  it("题不够：不给数，说还差几道，横条只画两条线", () => {
    const { text, ruler, html } = render({ remaining: 53 }, passGrade({ remaining: 53 }));
    expect(text).toContain("再做 53 题后开始估计");
    expect(text).toContain("—");
    expect(text).toContain("65 题");
    expect(ruler).toBe("还没有估计；合格线 72%，安全线 82%");
    expect(html).not.toContain("pass-bar-mark");
  });

  it("离得远", () => {
    const { text, ruler } = render(
      { rate: 46, remaining: 0, change: { days: 14, points: 3 } },
      passGrade({ grade: "D", next: { line: "pass", points: 26 } }),
    );
    expect(text).toContain("约 46 %");
    expect(text).toContain("先打基础");
    expect(text).toContain("比两周前 +3");
    expect(text).toContain("离合格线还差 26 个点");
    expect(ruler).toBe("预计 46%；合格线 72%，安全线 82%");
  });

  it("下降：用减号，不是连字符", () => {
    const { text } = render(
      { rate: 61, remaining: 0, change: { days: 14, points: -6 } },
      passGrade({ grade: "C", next: { line: "pass", points: 11 } }),
    );
    expect(text).toContain("还差一些");
    expect(text).toContain("比两周前 −6");
  });

  it("过线：下一条线是安全线", () => {
    const { text } = render({ rate: 75, remaining: 0 }, passGrade({ grade: "B", next: { line: "safety", points: 7 } }));
    expect(text).toContain("过线了，但不稳");
    expect(text).toContain("离安全线还差 7 个点");
    expect(text).not.toContain("两周前"); // 两周前还没有数 ⇒ 整句不出现
  });

  it("安全线以上：没有下一条线", () => {
    const { text } = render({ rate: 85, remaining: 0 }, passGrade({ grade: "A" }));
    expect(text).toContain("比较稳");
    expect(text).toContain("在安全线以上");
    expect(text).not.toContain("还差");
  });

  it("题库没有合格线：照样给数，不判断、不画横条", () => {
    const { text, ruler } = render({ rate: 58, remaining: 0 });
    expect(text).toContain("现在随机抽题，预计能对");
    expect(text).toContain("约 58 %");
    expect(text).toContain("没有官方合格线");
    expect(ruler).toBeUndefined();
  });

  it("⛔ 任何状态都不出现等级字母", () => {
    for (const grade of ["A", "B", "C", "D"] as const) {
      expect(render({ rate: 60, remaining: 0 }, passGrade({ grade })).text).not.toMatch(/[A-D]/);
    }
  });

  it("变化的天数跟着后端走，没有变化写 ±0", () => {
    const pg = passGrade({ grade: "C", next: { line: "pass", points: 4 } });
    expect(render({ rate: 68, remaining: 0, change: { days: 14, points: 0 } }, pg).text).toContain("比两周前 ±0");
    expect(render({ rate: 68, remaining: 0, change: { days: 10, points: 5 } }, pg).text).toContain("比 10 天前 +5");
  });

  it("标记与两条线的位置就是后端给的百分比", () => {
    const { html } = render({ rate: 68, remaining: 0 }, passGrade({ grade: "C", passRate: 60, safetyRate: 70 }));
    expect(html).toMatch(/pass-bar-mark" style="left:68%"/);
    expect(html).toMatch(/pass-bar-tick" style="left:60%"/);
    expect(html).toMatch(/pass-bar-tick" style="left:70%"/);
  });

  it("日文", () => {
    const { text, ruler } = render(
      { rate: 68, remaining: 0, change: { days: 14, points: 15 } },
      passGrade({ grade: "C", next: { line: "pass", points: 4 } }),
      { locale: "ja" },
    );
    expect(text).toContain("約 68 %");
    expect(text).toContain("もう少し");
    expect(text).toContain("2 週間前より +15");
    expect(text).toContain("合格ラインまであと 4 ポイント");
    expect(ruler).toBe("予想 68%。合格ライン 72%、安全ライン 82%");
  });
});
