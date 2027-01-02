import type { BankDetail, DrillContext } from "./claims";

/**
 * 「历年 / 分组」把一个题库切成哪几组。练题页列的就是它，首页的「开始做题」从第一组开始。
 *
 * 有卷子（session）的题库按卷子；只有一套的按题号每 groupSize 题一组。
 * ⛔ 分组不冒充考卷：第二种的名字是「第 1–100 题」，不是「第 1 套」。
 */
export type StudyGroup = { ctx: DrillContext; count?: number };

const DEFAULT_SIZE = 100;
export const groupSize = (bank: BankDetail) => bank.meta.groupSize ?? DEFAULT_SIZE;

/** 有没有一份份的考卷。没有的是按题号分的组，⛔ 不叫「历年」。 */
export const hasSessions = (bank: BankDetail) => (bank.stats.sessions ?? []).some((s) => s.session !== "");

export function studyGroups(bank: BankDetail): StudyGroup[] {
  const sessions = bank.stats.sessions ?? [];
  const named = sessions.filter((s) => s.session !== "");
  if (named.length > 0) return named.map((s) => ({ ctx: { mode: "year", session: s.session }, count: s.questionCount }));
  const all = sessions[0];
  if (!all) return [];
  const size = groupSize(bank);
  const out: StudyGroup[] = [];
  // 按题号区间切，⚠️ 不按「第几道」切：题号有缺（素材里少几题），区间才与原卷的编号对得上
  for (let from = Math.floor((all.noFrom - 1) / size) * size + 1; from <= all.noTo; from += size) {
    out.push({ ctx: { mode: "year", session: "", noFrom: from, noTo: Math.min(from + size - 1, all.noTo) } });
  }
  return out;
}
