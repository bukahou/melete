import { voteDistribution, type AnswerClaim } from "../claims";

/**
 * 各方对答案的说法，整理成「一方一行、一个选项一列」。
 *
 * ⛔ 不合并成一个「正确答案」：谁说了什么、差在哪，本身就是要学的东西。
 * 有几方就几行；投票按选项给了百分比的，百分比写在格子里。
 */
export type ClaimSource = AnswerClaim["source"];

export type ClaimRow = {
  source: ClaimSource;
  cells: Array<{ label: string; on: boolean; text: string }>;
  /** 多选题投的是整组答案，百分比说的是这一组，写在整行上 */
  share?: number;
};

export type ClaimTable = {
  /** none 一方都没有 · single 只有一方 · agree 都一样 · disagree 不一样 */
  verdict: "none" | "single" | "agree" | "disagree";
  rows: ClaimRow[];
  /** 每种答案各有谁主张，按出现的先后 */
  sides: Array<{ answer: string; sources: ClaimSource[] }>;
};

export function claimTable(claims: readonly AnswerClaim[], labels: readonly string[]): ClaimTable {
  const sides: ClaimTable["sides"] = [];
  const rows = claims.map((c): ClaimRow => {
    const side = sides.find((s) => s.answer === c.answer);
    if (side) side.sources.push(c.source);
    else sides.push({ answer: c.answer, sources: [c.source] });

    const votes = new Map(voteDistribution(c));
    const share = c.answer.length > 1 ? votes.get(c.answer) : undefined;
    return {
      source: c.source,
      cells: labels.map((label) => {
        const on = c.answer.includes(label);
        const percent = votes.get(label);
        return { label, on, text: percent != null ? `${percent}%` : on ? label : "" };
      }),
      ...(share != null ? { share } : {}),
    };
  });
  const verdict = claims.length === 0 ? "none" : claims.length === 1 ? "single" : sides.length === 1 ? "agree" : "disagree";
  return { verdict, rows, sides };
}

/**
 * 理由分两处放：AI 与别的哪一方不同、为什么，是一眼要看到的；其余的（没有分歧时的论证）跟完整解析放在一起。
 */
export function splitRationales(claims: readonly AnswerClaim[]): {
  dispute?: { claim: AnswerClaim; against: ClaimSource };
  others: AnswerClaim[];
} {
  const ai = claims.find((c) => c.source === "ai_verdict" && c.rationale);
  // 题库标注排在前面：与它不同时说的就是它
  const against = ai && claims.find((c) => c.source !== "ai_verdict" && c.answer !== ai.answer);
  const others = claims.filter((c) => c.rationale && !(against && c === ai));
  return against ? { dispute: { claim: ai, against: against.source }, others } : { others };
}
