import type { QuestionStatusSet, QuestionSummary, Tag, TopicCover } from "./claims";
import { GRID_PAGE } from "./gridPage";

/**
 * 题目列表的规则：题目列表页、自选条件、书签、用语集共用。
 * 这个文件不 import 服务端模块：客户端组件也要用。
 */

/** 列表里的一行要的东西。题干只留两行放得下的长度：列表是用来认出这道题的，⛔ 不是用来读题的。 */
export type QuestionItem = { id: number; no: number; stem: string; last: boolean | null; bookmarked: boolean; topic?: RowTopic; /** 停用的题：只有收藏与停用速查的列表里会有 */ retired?: boolean };
/** 这题最主要的那个考点：行上写它的名字、用它的封面。 */
export type RowTopic = { name: string; cover?: TopicCover };

const STEM_MAX = 120;

/** 自选条件与书签的列表一次取这么多行。 */
export const LIST_PAGE = 50;

/** 标签 → 一道题最主要的考点。tagIds 里考点按权重从高到低，第一个就是。 */
export function topicLookup(tags: readonly Tag[]): (q: QuestionSummary) => RowTopic | undefined {
  const topics = new Map(tags.filter((x) => x.type === "topic").map((x) => [x.id, { name: x.name, cover: x.cover }]));
  return (q) => q.tagIds.map((id) => topics.get(id)).find((x) => x !== undefined);
}

export const toQuestionItem = (q: QuestionSummary, topicOf?: (q: QuestionSummary) => RowTopic | undefined): QuestionItem => ({
  id: q.id, no: q.externalNo, stem: q.stem.replace(/\s+/g, " ").trim().slice(0, STEM_MAX), last: q.lastCorrect ?? null, bookmarked: q.bookmarked ?? false, topic: topicOf?.(q), ...(q.retired ? { retired: true } : {}),
});

/** 每道题上次对还是错，一个字一道题：y 对、x 错、- 没做过。与接口里考点的 marks 同一种写法。 */
export const marksOf = ({ items }: Pick<QuestionStatusSet, "items">): string =>
  items.map((q) => (q.lastCorrect === true ? "y" : q.lastCorrect === false ? "x" : "-")).join("");

/**
 * 数字格里的一格：写几号、上次对错、点了去哪。at 是它在集合里的第几题（从 0 数）；
 * 停用的题不在集合里，没有 at，点了去看那道题本身（id）。
 */
export type GridCell = { n: number; mark: string; at?: number; id?: number };

/** 从一串 marks 排出第 from 题起的一段格子，格子上写是第几题。 */
export const cellsOfMarks = (marks: string, from = 0): GridCell[] =>
  [...marks.slice(from, from + GRID_PAGE)].map((mark, i) => ({ n: from + i + 1, mark, at: from + i }));

/**
 * 一组题号的格子，写原来的题号；停用的题占着自己的格。page 是第几段（从 0 数），一段 GRID_PAGE 道能做的题：
 * 停用的跟着它后面那一道，排在最后面的跟着最后一道。
 */
export function cellsOfSet(set: Pick<QuestionStatusSet, "items" | "total">, page = 0): GridCell[] {
  const pageOf = (at: number) => Math.floor(Math.min(at, set.total - 1) / GRID_PAGE);
  const marks = marksOf(set);
  let next = 0; // 后面那道能做的是第几题；位置由接口给
  return set.items.flatMap((q, i) => {
    const at = q.retired ? undefined : q.offset ?? next;
    const here = pageOf(at ?? next) === page;
    if (at != null) next = at + 1;
    if (!here) return [];
    return [at == null ? { n: q.externalNo, mark: RETIRED_MARK, id: q.id } : { n: q.externalNo, mark: marks[i], at }];
  });
}

/** 停用的题在格子里的记号，与 marksOf 的 y、x、- 并列。 */
export const RETIRED_MARK = "r";

/**
 * 列表第 index 行点进去是第几道。收藏的题里当场取消了几道的话，那几道已经不在集合里了，后面的要往前挪 ——
 * ⛔ 不挪就会点第 5 行进到别的题，而且不报错。
 */
export const offsetInSet = (items: readonly QuestionItem[], index: number, removed: ReadonlySet<number>): number =>
  index - items.slice(0, index).filter((q) => removed.has(q.id)).length;

/**
 * 一句「这题考什么」（小结里错的那几题用）：考点名按权重用「 · 」连起来；没有考点退回题干开头。
 * topicName 只认考点 —— 考纲域等别的标签返回 undefined，自然被滤掉。
 */
export function questionLabel(
  tagIds: readonly number[] | undefined,
  topicName: (id: number) => string | undefined,
  stem: string,
): string {
  const names = (tagIds ?? []).map(topicName).filter((x): x is string => Boolean(x));
  return names.length > 0 ? names.join(" · ") : stem.replace(/\s+/g, " ").trim().slice(0, 90);
}

/**
 * 分段：按题号顺序走一遍，每个考纲域都连成一片（且不止一片）⇒ 按考纲域分段；否则整组一段。
 * ⭐ IPA 的考卷就是按分野排的（问 1–35 ストラテジ …），分段 = 它本来的结构；
 *   AWS 的考纲域在题号上是穿插的，硬分段会把一组拆成几十截 —— 那时一段就好。
 * ⛔ 不按题库名判断：规则只看数据本身。
 */
export function bandsByDomain<T>(rows: readonly T[], domainOf: (row: T) => number | undefined): Array<{ domain?: number; rows: T[] }> {
  const runs: Array<{ domain?: number; rows: T[] }> = [];
  for (const row of rows) {
    const d = domainOf(row);
    const last = runs.at(-1);
    if (last && last.domain === d) last.rows.push(row);
    else runs.push({ domain: d, rows: [row] });
  }
  const contiguous = runs.length > 1
    && runs.every((r) => r.domain != null)
    && new Set(runs.map((r) => r.domain)).size === runs.length;
  return contiguous ? runs : [{ rows: [...rows] }];
}

/** 一段（或整组）的「已答 / 掌握率」：已答 = 做过的题，掌握率 = 其中最近一次答对的（#9 的口径）。 */
export function bandStats(lasts: ReadonlyArray<boolean | null | undefined>): { total: number; answered: number; rate: number | null } {
  const answered = lasts.filter((x) => x != null).length;
  const correct = lasts.filter((x) => x === true).length;
  return { total: lasts.length, answered, rate: answered > 0 ? Math.round((correct / answered) * 100) : null };
}
