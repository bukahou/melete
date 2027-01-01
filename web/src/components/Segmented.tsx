import Link from "next/link";

export type Segment = { href: string; label: string; current: boolean };

/**
 * 几个里选一个，选了就换地址（四种练法、图表的期间）。手机上占满一行。
 * page：每一格是一页还是同一页的一种看法 —— 读屏念出来的「当前」不一样；同一页的换看法不记进历史、不滚回顶上。
 */
export function Segmented({ label, items, page }: { label: string; items: Segment[]; page: boolean }) {
  return (
    <nav aria-label={label} className="segmented">
      {items.map((x) => (
        <Link key={x.href} href={x.href} aria-current={x.current ? (page ? "page" : "true") : undefined} {...(!page && { replace: true, scroll: false })}>
          {x.label}
        </Link>
      ))}
    </nav>
  );
}
