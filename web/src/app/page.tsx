import { getLocale, getTranslations } from "next-intl/server";
import { ChooseBank } from "@/components/home/ChooseBank";
import { DomainProgress } from "@/components/home/DomainProgress";
import { Headline } from "@/components/home/Headline";
import { PracticeWays } from "@/components/home/PracticeWays";
import { RecentActivity } from "@/components/home/RecentActivity";
import { StartButton } from "@/components/home/StartButton";
import { MapLegend, TopicMap } from "@/components/home/TopicMap";
import { WeakestTopics } from "@/components/home/WeakestTopics";
import { getBank, getMyActivity, getMyProgress, getMyResume, getMyTopicMap, listBanks, resolveStudyBank } from "@/lib/api";
import { tagTypeLabel } from "@/lib/claims";
import { sessionLabel } from "@/lib/drillLabel";
import { groupSize, studyGroups } from "@/lib/studyGroups";

export const revalidate = 0;

/**
 * 首页：现在考怎么样 → 接着做 → 哪里弱 → 最近练了多少。只讲正在学的这一个题库。
 *
 * 是哪个题库由后端定（GET /me/bank），⛔ 前端不自己猜 —— iOS 与网页必须看到同一个。
 */
export default async function HomePage() {
  const [t, dash, locale, slug] = await Promise.all([getTranslations("home"), getTranslations("dash"), getLocale(), resolveStudyBank()]);
  if (!slug) return <ChooseBank t={t} banks={await listBanks()} />;

  const [bank, progress, resume, map, month, week] = await Promise.all([
    getBank(slug), getMyProgress(slug), getMyResume(slug), getMyTopicMap(slug), getMyActivity("30d", slug), getMyActivity("7d", slug),
  ]);
  const domain = tagTypeLabel(bank.meta, "domain", locale);
  const groups = studyGroups(bank);
  const first = groups[0];
  const firstLabel = first && (first.ctx.session
    ? sessionLabel(bank.meta, first.ctx.session, locale)
    : dash("rangeLabel", { from: first.ctx.noFrom ?? 1, to: first.ctx.noTo ?? 1 }));

  return (
    <>
      <Headline t={t} estimate={progress.estimate} passGrade={progress.passGrade}
                action={<StartButton t={t} slug={slug} cursor={resume.cursor} progress={progress} first={first} firstLabel={firstLabel} />} />

      <div className="home-cols">
        <section className="min-w-0">
          <div className="section-head"><h2 className="section-title">{t("map")}</h2><MapLegend t={t} /></div>
          {/* 地图有几十个链接：用键盘的人可以一步跳过去 */}
          <a href="#after-map" className="sr-only focus:not-sr-only focus:mb-2 focus:inline-block">{t("skipMap")}</a>
          <TopicMap t={t} slug={slug} map={map} />
          <span id="after-map" tabIndex={-1} />
        </section>
        <div className="grid content-start gap-8">
          <WeakestTopics t={t} slug={slug} weakest={map.weakest} />
          <PracticeWays t={t} slug={slug} domain={domain} domains={map.domains.length}
                        groups={first?.ctx.session ? t("wayYearBySession", { n: groups.length }) : t("wayYearBySize", { n: groups.length, size: groupSize(bank) })} />
        </div>
      </div>

      <div className="home-low">
        <RecentActivity t={t} locale={locale} activity={month} lately={week} />
        <DomainProgress t={t} label={domain} domains={map.domains} />
      </div>
    </>
  );
}
