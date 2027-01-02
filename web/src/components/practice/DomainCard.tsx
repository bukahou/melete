import Link from "next/link";
import { useTranslations } from "next-intl";
import type { SetSummary, TopicMapDomain } from "@/lib/claims";
import { CoverArt } from "../cover/CoverArt";
import { doneSentence, type PracticeT } from "./doneSentence";

export type DomainCounts = Pick<SetSummary, "total" | "answered" | "wrong">;
export type DomainPart = { title: string; href: string; counts: DomainCounts; parts?: DomainPart[] };

/** 一个考纲域：封面、占考试几成、做了多少。点进去是它的题目；考纲再往下分的，下面两层列在旁边。 */
export function DomainCard({ href, domain, lang, parts = [] }: { href: string; domain: TopicMapDomain; lang: string; parts?: DomainPart[] }) {
  const t = useTranslations("practice");
  const { questionCount, seenCount, wrongCount = 0, examWeight, cover } = domain;
  return (
    <section className={parts.length > 0 ? "domain-split" : undefined}>
      <Link href={href} prefetch={false} className="wide-card domain-card">
        <CoverArt cover={cover} framing="wide" />
        <span>
          <strong lang={lang}>{domain.name}</strong>
          <small className="num">
            {examWeight != null && <span>{t("weight", { w: examWeight })}</span>} <span>{partStat(t, { total: questionCount, answered: seenCount, wrong: wrongCount })}</span>
          </small>
          <span className="bar bar-progress"><span style={{ width: `${(seenCount / Math.max(1, questionCount)) * 100}%` }} /></span>
        </span>
      </Link>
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
      <small className="num">{partStat(t, counts)}</small>
    </Link>
  );
}

const partStat = (t: PracticeT, c: DomainCounts) => (c.answered === 0 ? t("partNone", { total: c.total }) : doneSentence(t, c));
