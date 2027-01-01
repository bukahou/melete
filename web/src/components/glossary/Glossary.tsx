"use client";

import { useDeferredValue, useEffect, useMemo, useRef, useState } from "react";
import { Search, X } from "lucide-react";
import { useTranslations } from "next-intl";
import { useSearchParams } from "next/navigation";
import { glossaryHref, glossaryView, openSection, visibleTerms, type GlossarySection, type GlossaryTerm, type GlossaryView } from "@/lib/glossary";
import { TERM_QUERY_ID } from "@/lib/keyboard";
import type { TermSheetData } from "@/lib/termSheet";
import { CategoryNav } from "./CategoryNav";
import { TermList } from "./TermList";
import { TermSheet } from "./TermSheet";
import { useTermSheet } from "./useTermSheet";

/** 停手这么久才把检索词写进地址、去取第一条的详情。 */
const SETTLE_MS = 250;

/**
 * 用语集：大检索框，下面三栏 —— 分类、术语、选中的那一个。窄的时候分类收成一个下拉，选中的术语排到列表前面。
 *
 * 现在看的是什么全从地址里来（useSearchParams），点一下就是改地址；没点过哪个术语时，右边给列表里的第一个。
 */
export function Glossary({ slug, terms, sections, initialSheet }: {
  slug: string; terms: GlossaryTerm[]; sections: GlossarySection[]; initialSheet?: TermSheetData;
}) {
  const t = useTranslations("glossary");
  const params = useSearchParams();
  const view = useMemo(() => glossaryView(params), [params]);
  const go = (next: GlossaryView, how: "push" | "replace" = "push") =>
    window.history[how === "push" ? "pushState" : "replaceState"](null, "", glossaryHref(slug, next));

  // 输入框自己记着打到哪了：每按一键就改地址的话，浏览器会嫌改得太勤
  const [typed, setTyped] = useState(view.q ?? "");
  const written = useRef(view.q ?? "");
  useEffect(() => {
    if ((view.q ?? "") === written.current) return;
    written.current = view.q ?? ""; // 地址从别处变了（后退、侧栏的检索）：输入框跟着
    setTyped(view.q ?? "");
  }, [view.q]);
  useEffect(() => {
    const q = typed.trim();
    if (q === written.current) return;
    const timer = setTimeout(() => { written.current = q; go(q ? { q } : {}, "replace"); }, SETTLE_MS);
    return () => clearTimeout(timer);
  });

  // 列表让位给打字：先把字显示出来，再画列表
  const query = useDeferredValue(typed);
  const now = useMemo<GlossaryView>(() => (query.trim() ? { q: query, term: view.term } : { ...view, q: undefined }), [query, view]);
  const { rows, onceFrom } = useMemo(() => visibleTerms(terms, sections, now), [terms, sections, now]);
  const chosen = view.term ?? rows[0]?.id;
  const { sheet, failed, retry } = useTermSheet(slug, chosen, initialSheet, view.term ? 0 : SETTLE_MS);

  // 窄的时候释义排在列表前面，点了下面的术语要回到它那里。第一次点时它还没摆出来，所以等地址换好、画完再滚
  const sheetBox = useRef<HTMLDivElement>(null);
  const jump = useRef(false);
  const toSheet = () => {
    const box = sheetBox.current;
    if (jump.current && box && getComputedStyle(box).position === "static") box.scrollIntoView({ block: "start" });
    jump.current = false;
  };
  useEffect(toSheet, [view.term]);
  const select = (term: number) => {
    jump.current = true;
    if (term === view.term) return toSheet();
    go({ ...(typed.trim() ? { q: typed.trim() } : { c: view.c, f: view.f }), term });
  };
  const browse = (next: GlossaryView) => {
    setTyped("");
    written.current = "";
    go(next);
    window.scrollTo(0, 0);
  };
  // 没点过、也不是某个分类的主条目：窄的时候先不摆出来，免得把列表顶下去
  const implied = !view.term && !(now.c && rows[0]?.lead);

  return (
    <>
      <div className="term-query">
        <Search size={20} strokeWidth={1.7} aria-hidden />
        <input id={TERM_QUERY_ID} type="search" value={typed} onChange={(e) => setTyped(e.target.value)} placeholder={t("searchPlaceholder")} aria-label={t("search")} autoComplete="off" />
        {typed && <button type="button" onClick={() => browse({})} aria-label={t("clear")}><X size={18} aria-hidden /></button>}
      </div>
      <div className="lexicon">
        <CategoryNav slug={slug} sections={sections} total={terms.length} view={typed.trim() ? {} : view} searching={typed.trim() !== ""} open={openSection(sections, view)} onBrowse={browse} />
        <div ref={sheetBox} className={`term-sheet ${implied ? "implied" : ""}`}>
          <TermSheet key={sheet?.id} slug={slug} sheet={sheet} stale={sheet?.id !== chosen} failed={failed} onRetry={retry}
                     onCategory={(c) => browse({ c })} />
        </div>
        <div className="min-w-0">
          {typed.trim() !== "" && <p role="status" className="mb-2 text-[0.84rem] text-muted">{t("hits", { n: rows.length })}</p>}
          <TermList key={`${now.c ?? ""}|${now.f ?? ""}|${now.q ?? ""}`} slug={slug} rows={rows} onceFrom={onceFrom} view={now} chosen={chosen} onSelect={select} />
        </div>
      </div>
    </>
  );
}
