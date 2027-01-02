"use client";

import { useEffect, useRef, type CSSProperties } from "react";
import Link from "next/link";

export type PillLink = { href: string; label: string; current?: boolean; /** 名字前面的色点：封面的颜色 */ hue?: number };

/**
 * 一排胶囊，点了就换地址（几种练法、图表的期间、第几段题）。放不下时手机上横着滑，电脑上折行。
 * page：每一个是一页还是同一页的一种看法 —— 读屏念出来的「当前」不一样；同一页的换看法不记进历史、不滚回顶上。
 */
export function PillNav({ label, items, page = false }: { label: string; items: PillLink[]; page?: boolean }) {
  const row = useRef<HTMLElement>(null);
  const at = items.findIndex((x) => x.current);
  // 手机上当前那一个可能在屏幕外：只横着滑这一排，⛔ 不用 scrollIntoView，它会把整页也滚动
  useEffect(() => {
    const nav = row.current!;
    const pill = nav.children[at] as HTMLElement | undefined;
    if (pill) nav.scrollLeft = pill.offsetLeft - nav.offsetLeft - (nav.clientWidth - pill.offsetWidth) / 2;
  }, [at]);
  return (
    <nav ref={row} aria-label={label} className="pills">
      {items.map((x) => (
        <Link key={x.href} href={x.href} prefetch={page ? undefined : false} className="pill num" aria-current={x.current ? (page ? "page" : "true") : undefined}
              {...(!page && { replace: true, scroll: false })}>
          {x.hue != null && <i aria-hidden style={{ "--hue": x.hue } as CSSProperties} />}
          {x.label}
        </Link>
      ))}
    </nav>
  );
}
