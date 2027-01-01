import Link from "next/link";
import { useTranslations } from "next-intl";

/** rate 没有 = 一题都没做过。parts 是往下再分的一层。 */
export type MasteryRow = { key: string; href: string; name: string; weight?: number; done: number; total: number; rate?: number; parts?: MasteryRow[] };

/** 掌握得怎样，一行一块，点了就去练那一块。次序是接口排好的：弱的在前，没做过的在最后。 */
export function MasteryTable({ title, note, rows, children }: { title: string; note: string; rows: MasteryRow[]; children?: React.ReactNode }) {
  return (
    <section className="mt-10">
      <div className="section-head"><h2 className="section-title">{title}</h2><span className="text-[0.84rem] text-muted">{note}</span></div>
      <div className="score-rows">{rows.map((r) => <div key={r.key}><Row {...r} />{r.parts?.map((p) => <Row {...p} key={p.key} nested />)}</div>)}</div>
      {children}
    </section>
  );
}

function Row({ href, name, weight, done, total, rate, nested }: MasteryRow & { nested?: boolean }) {
  const t = useTranslations("history");
  return (
    <Link href={href} prefetch={false} className={nested ? "nested" : undefined}>
      <strong>{name}{weight != null && <small>{t("weight", { w: weight })}</small>}</strong>
      <span>{t("doneOf", { done, total })}</span>
      <span className="bar"><span style={{ width: `${rate ?? 0}%` }} /></span>
      <b aria-label={rate != null ? t("rate", { n: rate }) : undefined}>{rate != null ? `${rate}%` : "—"}</b>
    </Link>
  );
}
