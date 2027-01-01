"use client";

import { useCallback, useState } from "react";
import type { DrillContext } from "@/lib/claims";
import { drillHref, type Via } from "@/lib/drillSpec";
import { offsetInSet, type QuestionItem } from "@/lib/questionSet";
import { QuestionRow } from "./QuestionRow";

const NONE: ReadonlySet<number> = new Set();

/**
 * 一列题目，点哪题从哪题开始做：第 i 行就是 context 这个集合的第 i 题（items 必须从第 start 题起、次序不变）。
 * removed 是当场取消了收藏的，只有「收藏」这种集合才会因此变短，见 useRemovedBookmarks。
 */
export function QuestionList({ slug, context, items, start = 0, via, removed = NONE, onBookmark }: {
  slug: string; context: DrillContext; items: QuestionItem[]; start?: number; via?: Via;
  removed?: ReadonlySet<number>; onBookmark?: (id: number, on: boolean) => void;
}) {
  return (
    <ol className="question-list">
      {items.map((q, i) => (
        <QuestionRow key={q.id} item={q} onBookmark={onBookmark}
                     href={removed.has(q.id) ? undefined : drillHref(slug, context, { i: start + offsetInSet(items, i, removed), via })} />
      ))}
    </ol>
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
