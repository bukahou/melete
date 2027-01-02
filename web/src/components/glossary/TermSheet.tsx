"use client";

import Link from "next/link";
import { useState } from "react";
import { useTranslations } from "next-intl";
import type { TopicCover } from "@/lib/claims";
import { categoryLabel } from "@/lib/glossary";
import { drillHref } from "@/lib/drillSpec";
import type { TermQuestions, TermSheetData } from "@/lib/termSheet";
import { CoverArt } from "../cover/CoverArt";
import { QuestionRow } from "../QuestionRow";

/** 一个术语：名字、释义、分类、在哪些题里出现过、把那几道题练一遍。点一题是看原题（答案摊开），⛔ 不是作答。 */
export function TermSheet({ slug, sheet, cover, stale, failed, onRetry, onCategory }: {
  slug: string; sheet?: TermSheetData; /** 它所在分类的封面 */ cover?: TopicCover; stale: boolean; failed: boolean; onRetry: () => void; onCategory: (category: string) => void;
}) {
  const t = useTranslations("glossary");
  if (failed) {
    return <div className="term-failed"><p>{t("sheetFailed")}</p><button type="button" className="btn-quiet mt-3" onClick={onRetry}>{t("retry")}</button></div>;
  }
  if (!sheet) return null;
  const { total } = sheet.questions;
  return (
    <article aria-busy={stale} className={`term-sheet ${stale ? "opacity-50" : ""}`}>
      <div className="term-scene"><CoverArt cover={cover} framing="wide" /></div>
      <h2>{sheet.name}</h2>
      {(sheet.sub || sheet.others.length > 0) && <p className="term-names">{[sheet.sub, ...sheet.others].filter(Boolean).join(" · ")}</p>}
      <p className="term-definition">{sheet.definition}</p>
      <button type="button" className="pill" onClick={() => onCategory(sheet.category)}>{t("category", { name: categoryLabel(sheet.category, t("general")) })}</button>
      <TermQuestionList slug={slug} id={sheet.id} initial={sheet.questions} />
      {sheet.practice && total > 0 && <Link href={drillHref(slug, sheet.practice)} className="btn mt-5">{t("practice", { n: total })}</Link>}
    </article>
  );
}

function TermQuestionList({ slug, id, initial }: { slug: string; id: number; initial: TermQuestions }) {
  const t = useTranslations("glossary");
  const p = useTranslations("practice");
  const [items, setItems] = useState(initial.items);
  const [failed, setFailed] = useState(false);
  const left = initial.total - items.length;

  async function more() {
    try {
      const res = await fetch(`/banks/${slug}/glossary/sheet?term=${id}&offset=${items.length}`);
      if (!res.ok) throw new Error(String(res.status));
      const page: TermQuestions = await res.json();
      setItems((now) => [...now, ...page.items]);
      setFailed(false);
    } catch {
      setFailed(true);
    }
  }
  return (
    <section>
      <h3>{t("usedIn", { n: initial.total })}</h3>
      <ol className="question-list">{items.map((q) => <QuestionRow key={q.id} item={q} href={`/questions/${q.id}`} />)}</ol>
      {left > 0 && <button type="button" className="list-more" onClick={more}>{p(failed ? "listFailed" : "listMore", { n: left })}</button>}
    </section>
  );
}
