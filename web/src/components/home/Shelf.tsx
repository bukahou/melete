"use client";

import Link from "next/link";
import { useEffect, useId, useRef, useState } from "react";
import { ChevronLeft, ChevronRight } from "lucide-react";
import { useTranslations } from "next-intl";
import { shelfEnds } from "@/lib/shelfEnds";

/** 一次翻过去多少：比一屏少一点，翻完还看得到刚才最边上的那张。 */
const PAGE = 0.85;

/**
 * 横着翻的一排卡片。触摸直接滑；键盘用 Tab 走到哪张就滚到哪张；鼠标点右上的箭头，到头的那一边停用。
 * 一屏放得下时没有箭头。
 */
export function Shelf({ title, note, more, children }: {
  title: string;
  note?: string;
  more?: { href: string; label: string };
  children: React.ReactNode;
}) {
  const t = useTranslations("home");
  const row = useRef<HTMLUListElement>(null);
  const heading = useId();
  const [ends, setEnds] = useState({ atStart: true, atEnd: false });

  useEffect(() => {
    const list = row.current!;
    const read = () => setEnds((was) => {
      const now = shelfEnds(list);
      return now.atStart === was.atStart && now.atEnd === was.atEnd ? was : now;
    });
    const resized = new ResizeObserver(read);
    resized.observe(list);
    list.addEventListener("scroll", read, { passive: true });
    return () => {
      resized.disconnect();
      list.removeEventListener("scroll", read);
    };
  }, []);

  const turn = (direction: 1 | -1) => row.current?.scrollBy({ left: direction * row.current.clientWidth * PAGE });

  return (
    <section className="home-section" aria-labelledby={heading}>
      <div className="section-head">
        <h2 id={heading}>{title}</h2>
        {note && <small>{note}</small>}
        <div className="section-side">
          {more && <Link href={more.href} className="text-link">{more.label}<ChevronRight size={15} aria-hidden /></Link>}
          {!(ends.atStart && ends.atEnd) && (
            <span className="shelf-arrows">
              <button type="button" aria-label={t("shelfBack")} disabled={ends.atStart} onClick={() => turn(-1)}><ChevronLeft size={16} aria-hidden /></button>
              <button type="button" aria-label={t("shelfForward")} disabled={ends.atEnd} onClick={() => turn(1)}><ChevronRight size={16} aria-hidden /></button>
            </span>
          )}
        </div>
      </div>
      <ul ref={row} className="shelf">{children}</ul>
    </section>
  );
}
