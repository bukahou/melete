import "server-only";

import { listQuestionStatuses, summarizeQuestions } from "./api";
import type { DrillContext, SetSummary } from "./claims";
import { isShrinking, listParams } from "./drillSpec";

/**
 * 「这一轮」做到哪了。数按每道题最近一次作答算 —— 学习侧只存事实，没有「一轮」这个状态。
 *
 * cells 是一题一格的上次对错，第 i 格就是这一轮的第 i 题；题太多画不下时没有，只有总数。
 * 会缩短的集合（错题、没做过的…）没有「第几题」可言：做完的题已经不在里面了，整个没有。
 */
export type Round = SetSummary & { cells?: Array<boolean | null> };

const MAX_CELLS = 100;

export async function loadRound(slug: string, context: DrillContext, total: number): Promise<Round | undefined> {
  if (isShrinking(context)) return undefined;
  const params = listParams(context);
  if (total > MAX_CELLS) return summarizeQuestions(slug, params);
  const { items, ...sum } = await listQuestionStatuses(slug, params);
  return { ...sum, cells: items.map((q) => q.lastCorrect ?? null) };
}
