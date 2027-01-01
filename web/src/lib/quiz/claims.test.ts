import { describe, expect, it } from "vitest";
import type { AnswerClaim } from "../claims";
import { claimTable, splitRationales } from "./claims";

const claim = (source: AnswerClaim["source"], answer: string, over: Partial<AnswerClaim> = {}): AnswerClaim => ({ source, answer, ...over });
const voted = (answer: string, distribution: Record<string, number>) => claim("community_vote", answer, { meta: { distribution } });
const shape = (t: ReturnType<typeof claimTable>) => t.rows.map((r) => `${r.source} ${r.cells.map((c) => (c.on ? `[${c.text}]` : c.text || "·")).join(" ")}${r.share != null ? ` ${r.share}%` : ""}`);

describe("各方说法的表", () => {
  const letters = ["A", "B", "C", "D"];

  it("三方不一致：一方一行，投票写百分比", () => {
    const t = claimTable([claim("bank_label", "A"), voted("B", { B: 86, A: 9 }), claim("ai_verdict", "B")], letters);
    expect(t.verdict).toBe("disagree");
    expect(shape(t)).toEqual(["bank_label [A] · · ·", "community_vote 9% [86%] · ·", "ai_verdict · [B] · ·"]);
    expect(t.sides).toEqual([{ answer: "A", sources: ["bank_label"] }, { answer: "B", sources: ["community_vote", "ai_verdict"] }]);
  });

  it("三方一致", () => {
    const t = claimTable([claim("bank_label", "C"), voted("C", { C: 100 }), claim("ai_verdict", "C")], letters);
    expect(t.verdict).toBe("agree");
    expect(t.sides).toHaveLength(1);
  });

  it("多选：投票投的是整组答案，百分比写在整行上，⛔ 不摊到每个字母", () => {
    const t = claimTable([claim("bank_label", "AC"), voted("AC", { AC: 97 })], ["A", "B", "C", "D", "E"]);
    expect(shape(t)).toEqual(["bank_label [A] · [C] · ·", "community_vote [A] · [C] · · 97%"]);
  });

  it("投票没有给分布：照常标出答案，不写百分比", () => {
    expect(shape(claimTable([claim("community_vote", "B")], letters))).toEqual(["community_vote · [B] · ·"]);
  });

  it("只有一方、一方都没有：不说「一致」", () => {
    expect(claimTable([claim("ai_verdict", "D")], letters).verdict).toBe("single");
    expect(claimTable([], letters)).toEqual({ verdict: "none", rows: [], sides: [] });
  });
});

describe("理由放在哪", () => {
  const why = { rationale: "因为……" };

  it("AI 与题库不同：单独拿出来讲", () => {
    const ai = claim("ai_verdict", "B", why);
    expect(splitRationales([claim("bank_label", "A"), claim("community_vote", "B"), ai])).toEqual({ dispute: { claim: ai, against: "bank_label" }, others: [] });
  });

  it("AI 与题库相同、与社区不同：说的是社区", () => {
    expect(splitRationales([claim("bank_label", "B"), claim("community_vote", "A"), claim("ai_verdict", "B", why)]).dispute?.against).toBe("community_vote");
  });

  it("没有分歧的理由不算「为什么不同意」，跟完整解析放在一起", () => {
    const ai = claim("ai_verdict", "B", why);
    expect(splitRationales([claim("bank_label", "B"), ai])).toEqual({ others: [ai] });
    expect(splitRationales([ai])).toEqual({ others: [ai] });
  });

  it("没写理由就都没有", () => {
    expect(splitRationales([claim("bank_label", "A"), claim("ai_verdict", "B")])).toEqual({ others: [] });
  });
});
