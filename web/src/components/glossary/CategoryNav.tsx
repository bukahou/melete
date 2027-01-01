"use client";

import { ChevronRight } from "lucide-react";
import { useTranslations } from "next-intl";
import { glossaryHref, type GlossarySection, type GlossaryView } from "@/lib/glossary";
import { plainClick } from "@/lib/plainClick";

/**
 * 分类：大类 › 分类，一次只展开一个大类，一百多个分类也放得下。窄的时候收成一个下拉。
 * 点大类 = 看整个大类，并展开下面的分类。
 */
export function CategoryNav({ slug, sections, total, view, searching, open, onBrowse }: {
  slug: string; sections: GlossarySection[]; total: number; view: GlossaryView; searching: boolean; open?: string; onBrowse: (view: GlossaryView) => void;
}) {
  const t = useTranslations("glossary");
  const entry = (next: GlossaryView, label: string, count: number, now: boolean, more?: { expanded?: boolean }) => (
    <a href={glossaryHref(slug, next)} aria-current={now ? "true" : undefined} onClick={plainClick(() => onBrowse(next))}>
      {more && <ChevronRight size={14} aria-hidden className={more.expanded ? "rotate-90" : ""} />}
      <span>{label}</span><small>{count}</small>
    </a>
  );
  const everything = !searching && !view.c && !view.f;
  return (
    <>
      <nav className="term-categories" aria-label={t("categories")}>
        {entry({}, t("all"), total, everything)}
        {sections.map((s) => s.heading ? (
          <div key={s.key}>
            {entry({ f: s.key }, s.heading, s.count, view.f === s.key && !view.c, { expanded: open === s.key })}
            {open === s.key && <div className="nested">{s.rows.map((r) => <div key={r.category}>{entry({ c: r.category }, r.label, r.count, view.c === r.category)}</div>)}</div>}
          </div>
        ) : s.rows.map((r) => <div key={r.category}>{entry({ c: r.category }, r.label, r.count, view.c === r.category)}</div>))}
      </nav>

      <select className="term-category-select" aria-label={t("categories")} value={view.c ? `c:${view.c}` : view.f ? `f:${view.f}` : ""}
              onChange={(e) => onBrowse(e.target.value.startsWith("c:") ? { c: e.target.value.slice(2) } : e.target.value ? { f: e.target.value.slice(2) } : {})}>
        <option value="">{t("all")}（{total}）</option>
        {sections.map((s) => s.heading ? (
          <optgroup key={s.key} label={s.heading}>
            <option value={`f:${s.key}`}>{s.heading}（{s.count}）</option>
            {s.rows.map((r) => <option key={r.category} value={`c:${r.category}`}>{r.label}（{r.count}）</option>)}
          </optgroup>
        ) : s.rows.map((r) => <option key={r.category} value={`c:${r.category}`}>{r.label}（{r.count}）</option>))}
      </select>
    </>
  );
}
