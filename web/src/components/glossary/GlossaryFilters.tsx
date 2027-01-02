"use client";

import type { CSSProperties } from "react";
import { useTranslations } from "next-intl";
import { glossaryHref, openSection, type GlossarySection, type GlossaryView } from "@/lib/glossary";
import { plainClick } from "@/lib/plainClick";

/**
 * 按大类、分类、字母挑。一行大类；选了大类，下面多一行它的分类；再一行字母，只列现在有的。
 * 点分类时字母清掉，点字母时分类留着 —— 字母是在这一批里再挑。
 */
export function GlossaryFilters({ slug, sections, total, letters, view, onBrowse }: {
  slug: string; sections: GlossarySection[]; total: number; letters: string[]; view: GlossaryView; onBrowse: (view: GlossaryView) => void;
}) {
  const t = useTranslations("glossary");
  const pill = (next: GlossaryView, label: string, now: boolean, extra: { count?: number; hue?: number } = {}) => (
    <a key={label} href={glossaryHref(slug, next)} className="pill" aria-current={now ? "true" : undefined} onClick={plainClick(() => onBrowse(next))}>
      {extra.hue != null && <i aria-hidden style={{ "--hue": extra.hue } as CSSProperties} />}
      {label}{extra.count != null && <small className="num">{extra.count}</small>}
    </a>
  );
  const open = sections.find((s) => s.key === openSection(sections, view));
  const headed = sections.some((s) => s.heading);
  const within = { c: view.c, f: view.f };
  return (
    <div className="term-filters">
      {headed && (
        <nav aria-label={t("sections")} className="pills">
          {pill({}, t("all"), !view.c && !view.f, { count: total })}
          {sections.map((s) => pill({ f: s.key }, s.heading ?? "", open === s, { count: s.count, hue: s.cover?.hue }))}
        </nav>
      )}
      {(open || !headed) && (
        <nav aria-label={t("categories")} className="pills">
          {open ? pill({ f: open.key }, t("allOf", { name: open.heading ?? "" }), !view.c, { count: open.count }) : pill({}, t("all"), !view.c, { count: total })}
          {(open ?? sections[0]).rows.map((r) => pill({ c: r.category }, r.label, view.c === r.category, { count: r.count }))}
        </nav>
      )}
      {letters.length > 1 && (
        <nav aria-label={t("letters")} className="term-letters">
          <a href={glossaryHref(slug, within)} aria-current={view.i ? undefined : "true"} onClick={plainClick(() => onBrowse(within))}>{t("all")}</a>
          {letters.map((i) => <a key={i} href={glossaryHref(slug, { ...within, i })} aria-current={view.i === i ? "true" : undefined} onClick={plainClick(() => onBrowse({ ...within, i }))}>{i}</a>)}
        </nav>
      )}
    </div>
  );
}
