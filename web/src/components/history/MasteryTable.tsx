import type { CSSProperties } from "react";
import Link from "next/link";
import { ChevronRight } from "lucide-react";
import { useTranslations } from "next-intl";
import type { TopicCover } from "@/lib/claims";
import { CoverArt } from "../cover/CoverArt";

/** rate 没有 = 一题都没做过。parts 是往下再分的一层。cover 给了就带一张小封面，横条也用它的颜色。 */
export type MasteryRow = { key: string; href: string; name: string; weight?: number; done: number; total: number; rate?: number; cover?: TopicCover; parts?: MasteryRow[] };

/** 掌握得怎样，一行一块，点了去看那一块。次序是接口排好的：弱的在前，没做过的在最后。 */
export function MasteryTable({ title, note, more, rows, children }: {
  title: string; note: string; more?: { href: string; label: string }; rows: MasteryRow[]; children?: React.ReactNode;
}) {
  return (
    <section className="home-section">
      <div className="section-head">
        <h2>{title}</h2><small>{note}</small>
        {more && <div className="section-side"><Link href={more.href} className="text-link">{more.label}<ChevronRight size={15} aria-hidden /></Link></div>}
      </div>
      <div className="score-rows">{rows.map((r) => <div key={r.key}><Row {...r} />{r.parts?.map((p) => <Row {...p} key={p.key} nested />)}</div>)}</div>
      {children}
    </section>
  );
}

function Row({ href, name, weight, done, total, rate, cover, nested }: MasteryRow & { nested?: boolean }) {
  const t = useTranslations("history");
  return (
    <Link href={href} prefetch={false} className={cover ? "with-cover" : nested ? "nested" : undefined}>
      {cover && <span className="row-cover"><CoverArt cover={cover} framing="wide" /></span>}
      <strong>{name}{weight != null && <small>{t("weight", { w: weight })}</small>}</strong>
      <span className="num">{t("doneOf", { done, total })}</span>
      <span className="bar" style={cover && ({ "--hue": cover.hue } as CSSProperties)}><span style={{ width: `${rate ?? 0}%` }} /></span>
      <b aria-label={rate != null ? t("rate", { n: rate }) : undefined}>{rate != null ? `${rate}%` : "—"}</b>
    </Link>
  );
}
