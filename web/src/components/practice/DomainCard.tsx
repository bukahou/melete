import Link from "next/link";
import { ChevronRight } from "lucide-react";
import { useTranslations } from "next-intl";
import type { QuestionStatusSet, SetSummary } from "@/lib/claims";
import { QuestionCells } from "./QuestionCells";

export type DomainCounts = Pick<SetSummary, "total" | "answered" | "wrong">;
export type DomainPart = { title: string; href: string; counts: DomainCounts; parts?: DomainPart[] };

/** 一个考纲域：占考试几成、一题一格、做了多少。整块点进去是它的题目列表；考纲再往下分的，下面两层列在里面。 */
export function DomainCard({ title, href, weight, set, parts = [] }: {
  title: string; href: string; weight?: number; set: QuestionStatusSet; parts?: DomainPart[];
}) {
  const t = useTranslations("practice");
  return (
    <section className="domain-card">
      <div className="domain-open">
        <h2><Link href={href} prefetch={false}>{title}<ChevronRight size={17} strokeWidth={1.7} aria-hidden /></Link>{weight != null && <span>{t("weight", { w: weight })}</span>}</h2>
        <QuestionCells set={set} tall />
        <p className="text-[0.84rem] text-muted">{domainStat(t, set)}</p>
      </div>
      {parts.length > 0 && (
        <ul className="domain-parts">
          {parts.map((p) => (
            <li key={p.href}>
              <PartRow {...p} />
              {p.parts && p.parts.length > 0 && <ul>{p.parts.map((x) => <li key={x.href}><PartRow {...x} /></li>)}</ul>}
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}

function PartRow({ title, href, counts }: DomainPart) {
  const t = useTranslations("practice");
  return (
    <Link href={href} prefetch={false}>
      <span>{title}</span>
      <small>{domainStat(t, counts)}</small>
    </Link>
  );
}

type T = ReturnType<typeof useTranslations<"practice">>;

const domainStat = (t: T, { total, answered, wrong }: DomainCounts) =>
  answered === 0 ? t("doneNone", { total }) : t(wrong > 0 ? "doneOf" : "doneOfAllRight", { total, answered, wrong });
