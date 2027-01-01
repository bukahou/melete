"use client";

import { useState } from "react";
import { useTranslations } from "next-intl";
import { useRouter } from "next/navigation";
import type { DrillContext } from "@/lib/claims";
import { pickQuery } from "@/lib/pickForm";
import type { QuestionItem } from "@/lib/questionSet";
import { fetchPage } from "./practice/PickBrowser";
import { QuestionList, useRemovedBookmarks } from "./QuestionList";

/** 收藏的题。当场取消的留在原处变淡，点错了能再点回来；页头的数跟着更新。 */
export function BookmarkList({ slug, context, initial, total }: { slug: string; context: DrillContext; initial: QuestionItem[]; total: number }) {
  const t = useTranslations("practice");
  const router = useRouter();
  const [items, setItems] = useState(initial);
  const [count] = useState(total); // 打开时有几题：取消了的还列在这里，⛔ 不跟着页头一起减
  const [failed, setFailed] = useState(false);
  const { removed, mark } = useRemovedBookmarks(true);

  async function more() {
    try {
      const page = await fetchPage(slug, pickQuery(context).toString(), items.length - removed.size);
      setItems((now) => [...now, ...page.items.filter((q) => !now.some((x) => x.id === q.id))]);
      setFailed(false);
    } catch {
      setFailed(true);
    }
  }
  return (
    <>
      <QuestionList slug={slug} context={context} items={items} via="bookmarks" removed={removed} onBookmark={(id, on) => { mark(id, on); router.refresh(); }} />
      {items.length < count && <button type="button" className="list-more" onClick={more}>{t(failed ? "listFailed" : "listMore", { n: count - items.length })}</button>}
    </>
  );
}
