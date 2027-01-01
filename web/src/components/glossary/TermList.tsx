"use client";

import { useEffect, useRef, useState } from "react";
import { useTranslations } from "next-intl";
import { glossaryHref, type GlossaryTerm, type GlossaryView } from "@/lib/glossary";
import { plainClick } from "@/lib/plainClick";

/** 一次画这么多行，快滚到底时再画一批：一千多行一起画，打字会卡。 */
const CHUNK = 80;

/**
 * 术语一行一个：名字、读音或正式名、考过几题。onceFrom 起的都只考过一次，另起一段。
 * 条件一变就换 key 重来，所以这里只管「画到第几行」。
 */
export function TermList({ slug, rows, onceFrom, view, chosen, onSelect }: {
  slug: string; rows: GlossaryTerm[]; onceFrom?: number; view: GlossaryView; chosen?: number; onSelect: (id: number) => void;
}) {
  const t = useTranslations("glossary");
  // 后退回来时要能停在选中的那一行上：至少画到它
  const [drawn, setDrawn] = useState(() => Math.max(CHUNK, rows.findIndex((x) => x.id === view.term) + CHUNK / 2));
  const end = useRef<HTMLDivElement>(null);
  const more = drawn < rows.length;
  useEffect(() => {
    if (!more || !end.current) return;
    const watch = new IntersectionObserver(([e]) => { if (e.isIntersecting) setDrawn((n) => n + CHUNK); }, { rootMargin: "1200px" });
    watch.observe(end.current);
    return () => watch.disconnect();
  }, [more, drawn]);

  if (rows.length === 0) return <div className="empty-box"><b>{t("noHit")}</b>{t("noHitHint")}</div>;
  return (
    <>
      <ol className="term-list" aria-label={t("terms")}>
        {rows.slice(0, drawn).map((x, i) => (
          <li key={x.id}>
            {i === onceFrom && <p>{t("onlyOnce")}</p>}
            <a href={glossaryHref(slug, { ...view, term: x.id })} aria-current={x.id === chosen ? "true" : undefined} onClick={plainClick(() => onSelect(x.id))}>
              <span><strong>{x.name}</strong>{x.sub && <span>{x.sub}</span>}</span>
              {x.count > 0 && <small>{t("inQuestions", { n: x.count })}</small>}
            </a>
          </li>
        ))}
      </ol>
      {more && <div ref={end} className="h-10" />}
    </>
  );
}
