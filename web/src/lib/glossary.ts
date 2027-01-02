import { localized, type BankMeta, type TermSummary, type TopicCover } from "./claims";

/**
 * 用语集：按大类 › 分类、字母挑出一批术语，点开一个看详情。选的是什么、检索词，全在地址里（GlossaryView）——
 * 刷新、后退、别人发来的链接都回到原处。
 *
 * 大类从哪来：考纲再往下分的题库用考纲的分组（topicTree）；有 topicFamilies 的用它；都没有就一个无标题的组。
 * 不在任何大类里的分类收进「其他」，⛔ 不让它们消失。
 *
 * 目录一次全给浏览器，挑哪些、排什么次序在这里做完，服务端画第一屏与浏览器里换分类、检索用的是同一份。
 */

/** 目录里的一条，名字与释义已按语言挑好。initial 是字母索引用的，由接口定。find 是检索用的：正式名、各语言名、读音，小写，一行一个。 */
export type GlossaryTerm = { id: number; name: string; sub?: string; category: string; lead: boolean; count: number; find: string; brief?: string; initial?: string };
/** cover 是这个分类的封面；一条术语用它所在分类的。 */
export type GlossaryRow = { category: string; label: string; count: number; cover?: TopicCover };
/** key 写在地址里（f=），所以不跟着界面语言变。 */
export type GlossarySection = { key: string; heading?: string; count: number; cover?: TopicCover; rows: GlossaryRow[] };
/** c 分类 · f 大类 · i 字母 · q 检索词 · term 选中的术语 */
export type GlossaryView = { c?: string; f?: string; i?: string; q?: string; term?: number };

export const GENERAL = "General";
const OTHER = "other";

/** 术语行的副标题：有读音给读音；显示名与正式名不同时给正式名（同名不重复）。 */
export const termSub = (x: { slug: string; reading?: string }, name: string) => x.reading ?? (name !== x.slug ? x.slug : undefined);

/** 其他语言的名字。与已经写出来的只差全角半角、空格的不算另一个名字。 */
export function otherNames(names: Record<string, string>, locale: string, shown: (string | undefined)[]): string[] {
  const plain = (s: string) => s.replace(/（/g, "(").replace(/）/g, ")").replace(/\s+/g, "");
  const seen = new Set(shown.filter((x): x is string => x != null).map(plain));
  return Object.entries(names).filter(([l]) => l !== locale).map(([, v]) => v).filter((v) => !seen.has(plain(v)) && Boolean(seen.add(plain(v))));
}

export const categoryLabel = (category: string, general: string) => (category === GENERAL ? general : category);

/** 目录：常考的在前，一样多的按读音或名字。之后无论怎么挑，都保持这个次序。 */
export function glossaryTerms(terms: readonly TermSummary[], locale: string): GlossaryTerm[] {
  const collator = new Intl.Collator(locale);
  return terms
    .map((x) => {
      const name = localized(x.names, locale, x.slug);
      const find = [x.slug, ...Object.values(x.names ?? {}), x.reading ?? ""].map((s) => s.toLowerCase()).join("\n");
      return { term: { id: x.id, name, sub: termSub(x, name), category: x.category, lead: x.lead, count: x.questionCount, find, brief: x.brief, initial: x.initial }, order: x.reading ?? name };
    })
    .sort((a, b) => b.term.count - a.term.count || collator.compare(a.order, b.order))
    .map((x) => x.term);
}

export function glossarySections(meta: BankMeta, terms: readonly Pick<TermSummary, "category" | "cover">[], locale: string, labels: { general: string; other: string }): GlossarySection[] {
  const count = new Map<string, number>();
  const covers = new Map<string, TopicCover>();
  for (const t of terms) {
    count.set(t.category, (count.get(t.category) ?? 0) + 1);
    if (t.cover) covers.set(t.category, t.cover);
  }
  const used = new Set<string>();
  const rowsOf = (categories: string[], sort: boolean): GlossaryRow[] => {
    const rows = categories
      .filter((c) => count.has(c) && !used.has(c))
      .map((c) => (used.add(c), { category: c, label: categoryLabel(c, labels.general), count: count.get(c)!, cover: covers.get(c) }));
    return sort ? rows.sort((a, b) => a.label.localeCompare(b.label, "en")) : rows;
  };

  const sections: Omit<GlossarySection, "count">[] = [];
  const tree = meta.topicTree ?? [];
  if (tree.length > 0) {
    for (const d of tree) for (const g of d.groups) sections.push({ key: g.name, heading: g.name, rows: rowsOf(g.topics, false) });
  } else {
    for (const f of meta.topicFamilies ?? []) sections.push({ key: localized(f.name, "en"), heading: localized(f.name, locale), rows: rowsOf(f.topics, true) });
  }
  const rest = rowsOf([...count.keys()], true);
  if (rest.length > 0) sections.push({ key: OTHER, heading: sections.length > 0 ? labels.other : undefined, rows: rest });
  return sections.filter((s) => s.rows.length > 0).map((s) => ({ ...s, count: s.rows.reduce((n, r) => n + r.count, 0), cover: s.rows.find((r) => r.cover)?.cover }));
}

/** 分类 → 封面。 */
export const categoryCovers = (sections: readonly GlossarySection[]): Map<string, TopicCover> =>
  new Map(sections.flatMap((s) => s.rows).flatMap((r) => (r.cover ? [[r.category, r.cover] as const] : [])));

/** 这一批里有哪些字母：英文在前，五十音在后，都不是的（#）放最后。 */
const lettersOf = (rows: readonly GlossaryTerm[]): string[] =>
  [...new Set(rows.flatMap((x) => x.initial ?? []))].sort((a, b) => Number(a === "#") - Number(b === "#") || (a < b ? -1 : 1));

/** 只出现过一次的另起一段，前面够多时才分：术语几乎都只出现一次的题库，分了整页都在下面那一段。 */
const ONCE_MIN_BEFORE = 5;

/**
 * 现在该列哪些。检索时在全部术语里找，以检索词开头的在前；选了分类时主条目（分类本身那一条）置顶 —— 先回答「它是什么」。
 * 字母在分类挑完之后再挑；letters 是挑字母之前这一批里有的，检索时没有。
 * onceFrom：从第几条起都只在一道题里出现过。
 */
export function visibleTerms(terms: readonly GlossaryTerm[], sections: readonly GlossarySection[], view: GlossaryView): { rows: GlossaryTerm[]; letters: string[]; onceFrom?: number } {
  const needle = view.q?.trim().toLowerCase();
  if (needle) {
    const hits = terms.filter((x) => x.find.includes(needle));
    const starts = (x: GlossaryTerm) => `\n${x.find}`.includes(`\n${needle}`);
    return { rows: [...hits.filter(starts), ...hits.filter((x) => !starts(x))], letters: [] };
  }
  let rows = [...terms];
  if (view.c) {
    rows = terms.filter((x) => x.category === view.c);
    rows = [...rows.filter((x) => x.lead), ...rows.filter((x) => !x.lead)];
  } else if (view.f) {
    const within = new Set(sections.find((s) => s.key === view.f)?.rows.map((r) => r.category));
    rows = terms.filter((x) => within.has(x.category));
  }
  const letters = lettersOf(rows);
  if (view.i) rows = rows.filter((x) => x.initial === view.i);
  const once = rows.findIndex((x) => x.count < 2 && !x.lead);
  return { rows, letters, onceFrom: once >= ONCE_MIN_BEFORE ? once : undefined };
}

/** 展开的是哪个大类：直接选了它，或者选了它下面的分类。 */
export const openSection = (sections: readonly GlossarySection[], view: GlossaryView) =>
  view.c ? sections.find((s) => s.rows.some((r) => r.category === view.c))?.key : view.f;

type Search = { get(key: string): string | null };

/** 地址 → 现在看的是什么。c=* 是以前「全部术语」的写法。 */
export function glossaryView(q: Search): GlossaryView {
  const text = (key: string) => q.get(key) || undefined;
  const c = text("c"), term = Number(q.get("term"));
  return { c: c === "*" ? undefined : c, f: text("f"), i: text("i"), q: text("q"), term: Number.isInteger(term) && term > 0 ? term : undefined };
}

export function glossaryHref(slug: string, { c, f, i, q, term }: GlossaryView): string {
  const s = new URLSearchParams();
  if (c) s.set("c", c);
  if (f) s.set("f", f);
  if (i) s.set("i", i);
  if (q) s.set("q", q);
  if (term) s.set("term", String(term));
  const qs = s.toString();
  return `/banks/${slug}/glossary${qs ? `?${qs}` : ""}`;
}
