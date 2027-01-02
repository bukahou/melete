"use client";

import { useDeferredValue, useEffect, useMemo, useRef, useState } from "react";
import { Search, X } from "lucide-react";
import { useTranslations } from "next-intl";
import { useSearchParams } from "next/navigation";
import { categoryCovers, glossaryHref, glossaryView, visibleTerms, type GlossarySection, type GlossaryTerm, type GlossaryView } from "@/lib/glossary";
import { TERM_QUERY_ID } from "@/lib/keyboard";
import type { TermSheetData } from "@/lib/termSheet";
import { GlossaryFilters } from "./GlossaryFilters";
import { TermCards } from "./TermCards";
import { TermDrawer } from "./TermDrawer";
import { TermSheet } from "./TermSheet";
import { useTermSheet } from "./useTermSheet";

/** 停手这么久才把检索词写进地址。 */
const SETTLE_MS = 250;

/**
 * 用语集：检索框，按大类、分类、字母挑，下面一张卡一个术语；点开一个，详情从边上出来。
 *
 * 现在看的是什么全从地址里来（useSearchParams），点一下就是改地址：后退会关上详情，链接发给别人打开就是它。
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
    written.current = view.q ?? ""; // 地址从别处变了（后退、顶栏的检索）：输入框跟着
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
  const searching = typed.trim() !== "";
  const now = useMemo<GlossaryView>(() => (query.trim() ? { q: query, term: view.term } : { ...view, q: undefined }), [query, view]);
  const { rows, letters, onceFrom } = useMemo(() => visibleTerms(terms, sections, now), [terms, sections, now]);
  const covers = useMemo(() => categoryCovers(sections), [sections]);
  const { sheet, failed, retry } = useTermSheet(slug, view.term, initialSheet);

  /** 详情下面那一页：检索词，或者挑的大类、分类、字母。 */
  const under: GlossaryView = searching ? { q: typed.trim() } : { c: view.c, f: view.f, i: view.i };
  const opened = useRef(false); // 详情是不是在这一页里点开的：是就退回一步，⛔ 不多留一条记录
  const select = (term: number) => {
    opened.current = true;
    go({ ...under, term });
  };
  const close = () => {
    if (opened.current) window.history.back();
    else go(under, "replace");
    opened.current = false;
  };
  const browse = (next: GlossaryView) => {
    setTyped("");
    written.current = "";
    opened.current = false;
    go(next);
  };

  return (
    <>
      <div className="term-query">
        <Search size={19} strokeWidth={1.8} aria-hidden />
        <input id={TERM_QUERY_ID} type="search" value={typed} onChange={(e) => setTyped(e.target.value)} placeholder={t("searchPlaceholder")} aria-label={t("search")} autoComplete="off" />
        {typed && <button type="button" onClick={() => browse({})} aria-label={t("clear")}><X size={18} aria-hidden /></button>}
      </div>
      {searching
        ? <p role="status" className="term-hits num">{t("hits", { n: rows.length })}</p>
        : <GlossaryFilters slug={slug} sections={sections} total={terms.length} letters={letters} view={view} onBrowse={browse} />}
      <TermCards key={`${now.c ?? ""}|${now.f ?? ""}|${now.i ?? ""}|${now.q ?? ""}`} slug={slug} rows={rows} onceFrom={onceFrom} covers={covers} view={now} onSelect={select} />
      <TermDrawer open={view.term != null} label={sheet?.name} onClose={close}>
        <TermSheet key={sheet?.id} slug={slug} sheet={sheet} cover={sheet && covers.get(sheet.category)} stale={view.term != null && sheet?.id !== view.term} failed={failed} onRetry={retry}
                   onCategory={(c) => browse({ c })} />
      </TermDrawer>
    </>
  );
}
