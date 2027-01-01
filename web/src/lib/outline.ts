import type { BankMeta } from "./claims";

/**
 * 一个考纲域下面的分组，每组带上它的考点。只有考纲再往下分的题库（meta.topicTree）才有。
 * ⚠️ 考纲里列的考点可能一道题都没有，库里也就没有那个标签 —— 跳过；一个考点都不剩的分组也跳过。
 */
export function outlineGroups<T>(meta: BankMeta, domain: string, topics: readonly T[], valueOf: (topic: T) => string): { name: string; topics: T[] }[] {
  const byValue = new Map(topics.map((x) => [valueOf(x), x]));
  return ((meta.topicTree ?? []).find((d) => d.domain === domain)?.groups ?? [])
    .map((g) => ({ name: g.name, topics: g.topics.map((v) => byValue.get(v)).filter((x): x is T => x !== undefined) }))
    .filter((g) => g.topics.length > 0);
}
