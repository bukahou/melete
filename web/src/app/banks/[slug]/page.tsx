import Link from "next/link";
import { getLocale, getTranslations } from "next-intl/server";
import { ActivityCharts } from "@/components/history/ActivityCharts";
import { HistoryFigures } from "@/components/history/HistoryFigures";
import { MasteryTable, type MasteryRow } from "@/components/history/MasteryTable";
import { ExamRuler } from "@/components/home/ExamRuler";
import { gapSentence } from "@/components/home/text";
import { Segmented } from "@/components/Segmented";
import { getBank, getMyActivity, getMyOverview, getMyProgress, getMyTagStats, summarizeQuestions } from "@/lib/api";
import { orNotFound } from "@/lib/bankPage";
import { tagTypeLabel, tagWeight, type ActivityRange, type BankDetail, type SetSummary, type TagStat } from "@/lib/claims";
import { drillHref, listParams } from "@/lib/drillSpec";
import { outlineGroups } from "@/lib/outline";
import { studyGroups } from "@/lib/studyGroups";

export const revalidate = 0;

const RANGES = ["30d", "90d", "all"] as const satisfies readonly ActivityRange[];
/** 考点先列这么多，其余点开再看。 */
const TOPICS_FIRST = 8;

/** 学习履历：现在考怎么样 → 练了多少、正确率怎么走 → 哪一块弱（点了就去练）。 */
export default async function HistoryPage({ params, searchParams }: {
  params: Promise<{ slug: string }>; searchParams: Promise<{ range?: string; all?: string }>;
}) {
  const [{ slug }, sp] = await Promise.all([params, searchParams]);
  const range = RANGES.find((r) => r === sp.range) ?? "30d";
  const showAll = sp.all === "1";
  const here = (next: { range?: string; all?: boolean }) => {
    const q = new URLSearchParams();
    if ((next.range ?? range) !== "30d") q.set("range", next.range ?? range);
    if (next.all ?? showAll) q.set("all", "1");
    return `/banks/${slug}${q.size > 0 ? `?${q}` : ""}`;
  };

  const [t, home, locale, bank] = await Promise.all([getTranslations("history"), getTranslations("home"), getLocale(), orNotFound(getBank(slug))]);
  const [progress, activity, week, overview, domains, topics] = await Promise.all([
    getMyProgress(slug), getMyActivity(range, slug), getMyActivity("7d", slug), getMyOverview(), getMyTagStats("domain", 0, slug), getMyTagStats("topic", 0, slug),
  ]);
  const { estimate, passGrade } = progress;
  const started = progress.attemptCount > 0;
  const first = studyGroups(bank)[0];
  const domainRows = await Promise.all(domains.map((d) => domainRow(bank, d, topics)));
  const topicName = tagTypeLabel(bank.meta, "topic", locale);

  return (
    <>
      <header className="page-head">
        <div>
          <h1>{t("title")}</h1>
          <p>{estimate.rate != null && home(passGrade ? "expected" : "expectedNoLine", { rate: estimate.rate })}{gapSentence(home, estimate, passGrade)}</p>
        </div>
        {started && <Segmented page={false} label={t("range")} items={RANGES.map((r) => ({ href: here({ range: r }), label: t(`range_${r}`), current: r === range }))} />}
      </header>
      <ExamRuler t={home} rate={estimate.rate} line={passGrade && { pass: passGrade.passRate, safety: passGrade.safetyRate }} />

      {!started ? (
        <div className="empty-box">
          <b>{t("empty")}</b>{t("emptyHint")}
          {first && <div className="mt-5"><Link href={drillHref(slug, first.ctx, { via: "history" })} className="btn">{t("first")}</Link></div>}
        </div>
      ) : (
        <>
          <HistoryFigures progress={progress} weekAttempts={week.total.attemptCount} streakDays={overview.streakDays} />
          {activity.total.attemptCount > 0
            ? <ActivityCharts key={range} activity={activity} safetyRate={passGrade?.safetyRate} />
            : <div className="empty-box">{t("quiet")} {range !== "all" && <Link className="text-link" href={here({ range: "all" })} scroll={false} replace>{t("quietAll")}</Link>}</div>}
        </>
      )}

      <MasteryTable title={t(started ? "domains" : "domainsUnseen", { n: domains.length, domain: tagTypeLabel(bank.meta, "domain", locale) })} note={t("masteryNote")} rows={domainRows} />
      {started && (
        <MasteryTable title={t("topics", { topic: topicName })} note={t("weakHint")} rows={(showAll ? topics : topics.slice(0, TOPICS_FIRST)).map((x) => statRow(slug, x))}>
          {topics.length > TOPICS_FIRST && (
            <Link href={here({ all: !showAll })} scroll={false} replace className="btn-quiet mt-4">{showAll ? t("collapse") : t("showMore", { n: topics.length - TOPICS_FIRST })}</Link>
          )}
        </MasteryTable>
      )}
    </>
  );
}

const practise = (slug: string, tagIds: number[]) => drillHref(slug, { mode: "domain", tagIds }, { via: "history" });

const statRow = (slug: string, s: TagStat): MasteryRow => ({
  key: String(s.tagId), href: practise(slug, [s.tagId]), name: s.name, done: s.total, total: s.questionCount, rate: s.total > 0 ? Math.round(s.rate) : undefined,
});

/** 一个考纲域；考纲再往下分的，把分组列在它下面。分组不是标签，没有现成的统计，逐个问小结。 */
async function domainRow(bank: BankDetail, domain: TagStat, topics: TagStat[]): Promise<MasteryRow> {
  const parts = await Promise.all(outlineGroups(bank.meta, domain.value, topics, (x) => x.value).map(async (g) => {
    const tagIds = g.topics.map((x) => x.tagId);
    const sum: SetSummary = await summarizeQuestions(bank.slug, listParams({ mode: "domain", tagIds }));
    return { key: g.name, href: practise(bank.slug, tagIds), name: g.name, done: sum.answered, total: sum.total, rate: sum.answered > 0 ? Math.round((sum.correct / sum.answered) * 100) : undefined };
  }));
  return { ...statRow(bank.slug, domain), weight: tagWeight(bank.meta, domain), parts };
}
