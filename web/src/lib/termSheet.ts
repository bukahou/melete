import "server-only";

import { getTerm, listBankTags, listQuestions } from "./api";
import { optional } from "./bankPage";
import { localized, type DrillContext } from "./claims";
import { listParams } from "./drillSpec";
import { otherNames, termSub } from "./glossary";
import { topicLookup, toQuestionItem, type QuestionItem } from "./questionSet";

/** 用语集里点开的那一张：一个术语的全部内容，已按语言挑好。 */
export type TermSheetData = {
  id: number;
  name: string;
  sub?: string;
  others: string[];
  definition: string;
  category: string;
  /** 练它的那几道题用的出处；没有就不给按钮 */
  practice?: DrillContext;
  questions: TermQuestions;
};

export type TermQuestions = { total: number; items: QuestionItem[] };

/** 先列这么多题，「再看」每次再加 TERM_QUESTIONS_MORE。 */
const TERM_QUESTIONS_FIRST = 5;
const TERM_QUESTIONS_MORE = 20;

/** 没有这个术语时接口是 404，照抛。 */
export async function loadTermSheet(slug: string, id: number, locale: string): Promise<TermSheetData | undefined> {
  const [term, questions] = await Promise.all([getTerm(id), loadTermQuestions(slug, id, 0)]);
  if (term.bankSlug !== slug) return undefined;
  const name = localized(term.names, locale, term.slug);
  const sub = termSub(term, name);
  return {
    id, name, sub, others: otherNames(term.names, locale, [name, sub]), definition: localized(term.definition, locale),
    category: term.category, practice: term.practice, questions,
  };
}

export async function loadTermQuestions(slug: string, id: number, offset: number): Promise<TermQuestions> {
  const limit = offset === 0 ? TERM_QUESTIONS_FIRST : TERM_QUESTIONS_MORE;
  const [page, topics] = await Promise.all([
    listQuestions(slug, { ...listParams({ mode: "domain", termId: id }), limit, offset, fresh: true }), listBankTags(slug, "topic"),
  ]);
  const topicOf = topicLookup(topics);
  return { total: page.total, items: page.items.map((q) => toQuestionItem(q, topicOf)) };
}

/** 只要名字。取不到就没有名字，⛔ 不为它让做题页打不开。 */
export async function loadTermName(id: number, locale: string): Promise<string | undefined> {
  const term = await optional(getTerm(id));
  return term && localized(term.names, locale, term.slug);
}
