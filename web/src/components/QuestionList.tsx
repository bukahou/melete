"use client";

import { useCallback, useState } from "react";
import { useTranslations } from "next-intl";
import type { DrillContext } from "@/lib/claims";
import { drillHref, type Via } from "@/lib/drillSpec";
import { offsetInSet, type QuestionItem } from "@/lib/questionSet";
import { QuestionRow } from "./QuestionRow";

/** 一个考点的页面先摆这么多行，下面还有同类的考点。 */
const PREVIEW = 20;
const NONE: ReadonlySet<number> = new Set();

/**
 * 一列题目，点哪题从哪题开始做：第 i 行就是 context 这个集合的第 i 题（items 必须从第 start 题起、次序不变）。
 * removed 是当场取消了收藏的，只有「收藏」这种集合才会因此变短，见 useRemovedBookmarks。
 * ofOneTopic：都是同一个考点的题，行上写第几题，⛔ 不重复同一张封面；先摆 PREVIEW 行，其余点开再看。
 */
export function QuestionList({ slug, context, items, start = 0, via, ofOneTopic, removed = NONE, onBookmark }: {
  slug: string; context: DrillContext; items: QuestionItem[]; start?: number; via?: Via; ofOneTopic?: boolean;
  removed?: ReadonlySet<number>; onBookmark?: (id: number, on: boolean) => void;
}) {
  const t = useTranslations("practice");
  const [all, setAll] = useState(!ofOneTopic || items.length <= PREVIEW);
  return (
    <>
    <ol className="question-list">
      {(all ? items : items.slice(0, PREVIEW)).map((q, i) => (
        <QuestionRow key={q.id} item={q} onBookmark={onBookmark} position={ofOneTopic ? start + i + 1 : undefined}
                     href={removed.has(q.id) ? undefined : drillHref(slug, context, { i: start + offsetInSet(items, i, removed), via })} />
      ))}
    </ol>
    {!all && <button type="button" className="list-more" onClick={() => setAll(true)}>{t("listMore", { n: items.length - PREVIEW })}</button>}
    </>
  );
}

/** 在「收藏」的列表里当场取消了哪几题。别的集合不因为取消收藏而变短，active 给 false。 */
export function useRemovedBookmarks(active: boolean) {
  const [removed, setRemoved] = useState<ReadonlySet<number>>(NONE);
  const mark = useCallback((id: number, on: boolean) => {
    if (!active) return;
    setRemoved((now) => {
      const next = new Set(now);
      if (on) next.delete(id); else next.add(id);
      return next;
    });
  }, [active]);
  const reset = useCallback(() => setRemoved(NONE), []);
  return { removed, mark, reset };
}
