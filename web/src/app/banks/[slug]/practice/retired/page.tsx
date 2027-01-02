import Link from "next/link";
import { notFound } from "next/navigation";
import { getLocale, getTranslations } from "next-intl/server";
import { Play } from "lucide-react";
import { RenamedList } from "@/components/currency/RenamedList";
import { StageDate } from "@/components/currency/StageDate";
import { MarkLegend } from "@/components/MarkLegend";
import { Section } from "@/components/Page";
import { SceneHead } from "@/components/SceneHead";
import { getBankCurrency } from "@/lib/api";
import { orNotFound } from "@/lib/bankPage";
import { drillHref, practiceHref } from "@/lib/drillSpec";
import { longDate } from "@/lib/format";

export const revalidate = 0;

/**
 * 停用速查：题库里用到的、AWS 已经停用的东西，一样一条；下面是只改了名字的。
 * 没有标记的题库没有这一页（各处的入口也不出现）。
 */
export default async function RetiredPage({ params }: { params: Promise<{ slug: string }> }) {
  const { slug } = await params;
  const [t, practice, locale, { retired, renamed, checkedOn }] = await Promise.all([
    getTranslations("retired"), getTranslations("practice"), getLocale(), orNotFound(getBankCurrency(slug)),
  ]);
  if (retired.length === 0) notFound();
  const say = (last?: boolean) => practice(last === true ? "lastRight" : last === false ? "lastWrong" : "lastNone");
  const total = new Set(retired.flatMap((x) => x.questions.map((q) => q.id))).size;
  const [names, methods] = [renamed.filter((x) => x.kind === "renamed"), renamed.filter((x) => x.kind === "superseded")];
  return (
    <>
      <SceneHead back={{ href: practiceHref(slug, "topic"), label: practice("title") }} title={practice("retiredTitle")} count={practice("questionTotal", { n: total })} sub={t("sub")} />
      <MarkLegend />
      <ol className="retired-list">
        {retired.map((x) => (
          <li key={x.key} id={x.key}>
            <header>
              <h2>{x.name}</h2>
              <StageDate item={x} />
            </header>
            <div>
              <p>{x.about}</p>
              <dl>
                <dt>{t("now")}</dt><dd>{x.replacement ?? t("noReplacement")}</dd>
                <dt>{t("exam")}</dt><dd>{x.exam.status === "not_listed" ? t("exam_not_listed") : t(`exam_${x.exam.status}`, { name: x.exam.name ?? "" })}</dd>
                <dt>{t("questions")}</dt>
                <dd className="retired-questions num">
                  {x.questions.map((q) => (
                    <Link key={q.id} href={`/questions/${q.id}`} prefetch={false} data-mark={q.lastCorrect === true ? "y" : q.lastCorrect === false ? "x" : "-"}
                          aria-label={t("questionNo", { no: q.externalNo, state: say(q.lastCorrect) })}>#{q.externalNo}</Link>
                  ))}
                </dd>
              </dl>
              <p className="retired-actions">
                <Link href={drillHref(slug, x.practice)} prefetch={false} className="btn-quiet"><Play size={14} fill="currentColor" strokeWidth={0} aria-hidden />{t("practice", { n: x.questions.length })}</Link>
                <a href={x.sources[0]} target="_blank" rel="noopener" className="text-link">{t("source")}</a>
              </p>
            </div>
          </li>
        ))}
      </ol>
      {names.length > 0 && <Section title={t("renamedTitle")} side={t("renamedSide")}><RenamedList items={names} /></Section>}
      {methods.length > 0 && <Section title={t("supersededTitle")} side={t("supersededSide")}><RenamedList items={methods} /></Section>}
      {checkedOn && <p className="num mt-7 text-[0.84rem] text-muted">{t("checked", { date: longDate(checkedOn, locale) })}</p>}
    </>
  );
}
