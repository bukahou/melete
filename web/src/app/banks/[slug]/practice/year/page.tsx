import { notFound } from "next/navigation";
import { getLocale, getTranslations } from "next-intl/server";
import { ApiError, getBank, summarizeQuestions, type BankDetail } from "@/lib/api";
import { listParams, setHref } from "@/lib/drillSpec";
import { sessionLabel } from "@/lib/drillLabel";
import { groupSize, studyGroups } from "@/lib/studyGroups";
import { PracticeShell } from "@/components/PracticeShell";
import { EntryHead, EntryRow } from "@/components/EntryList";

export const revalidate = 0;

/** 历年 / 分组：分法见 lib/studyGroups。点进去先到这一组的题目列表，点哪题从哪题开始。 */
export default async function YearPage({ params }: { params: Promise<{ slug: string }> }) {
  const { slug } = await params;
  const [t, dash, locale] = await Promise.all([getTranslations("practice"), getTranslations("dash"), getLocale()]);
  let bank: BankDetail;
  try {
    bank = await getBank(slug);
  } catch (e) {
    if (e instanceof ApiError && e.status === 404) notFound();
    throw e;
  }
  const rows = studyGroups(bank);
  const sums = await Promise.all(rows.map((r) => summarizeQuestions(slug, listParams(r.ctx))));
  const size = groupSize(bank);
  const bySession = rows.some((r) => r.ctx.session);

  return (
    <PracticeShell home={t("home")} title={dash("drillYear")} sub={t("yearSub", { size })}>
      <section>
        <EntryHead title={bySession ? t("groupBySession") : t("groupBySize", { size })} columns />
        {rows.map((r, i) => (
          <EntryRow
            key={i}
            href={setHref(slug, r.ctx)}
            title={r.ctx.session
              ? sessionLabel(bank.meta, r.ctx.session, locale)
              : dash("rangeLabel", { from: r.ctx.noFrom ?? 1, to: r.ctx.noTo ?? 1 })}
            stats={sums[i]}
          />
        ))}
      </section>
    </PracticeShell>
  );
}
