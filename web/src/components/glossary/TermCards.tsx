"use client";

import { useEffect, useRef, useState } from "react";
import { useTranslations } from "next-intl";
import type { TopicCover } from "@/lib/claims";
import { categoryLabel, glossaryHref, type GlossaryTerm, type GlossaryView } from "@/lib/glossary";
import { plainClick } from "@/lib/plainClick";
import { CoverArt } from "../cover/CoverArt";

/** 一次画这么多张，快滚到底时再画一批：两千多张一起画，打字会卡。 */
const CHUNK = 60;

/**
 * 术语一张卡一个：分类的封面、名字、考过几题、释义的前几行。onceFrom 起的都只考过一次，另起一段，⛔ 不折叠。
 * 条件一变就换 key 重来，所以这里只管「画到第几张」。
 */
export function TermCards({ slug, rows, onceFrom, covers, view, onSelect }: {
  slug: string; rows: GlossaryTerm[]; onceFrom?: number; /** 分类 → 封面 */ covers: ReadonlyMap<string, TopicCover>; view: GlossaryView; onSelect: (id: number) => void;
}) {
  const t = useTranslations("glossary");
  // 后退回来时要能停在刚才看的那一张上：至少画到它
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
      <ol className="term-cards" aria-label={t("terms")}>
        {rows.slice(0, drawn).map((x, i) => [
          i === onceFrom && <li key="once" className="term-once">{t("onlyOnce")}</li>,
          <li key={x.id}>
            <a href={glossaryHref(slug, { ...view, term: x.id })} aria-current={x.id === view.term ? "true" : undefined} onClick={plainClick(() => onSelect(x.id))}>
              <span className="term-head">
                <span className="cover-thumb"><CoverArt cover={covers.get(x.category)} framing="square" /></span>
                <span>
                  <strong>{x.name}</strong>
                  <small className="num">{[categoryLabel(x.category, t("general")), x.count > 0 && t("inQuestions", { n: x.count })].filter(Boolean).join(" · ")}</small>
                </span>
              </span>
              {x.brief && <p>{x.brief}</p>}
            </a>
          </li>,
        ])}
      </ol>
      {more && <div ref={end} className="h-10" />}
    </>
  );
}
