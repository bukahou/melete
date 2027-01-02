import Link from "next/link";
import { getLocale, getTranslations } from "next-intl/server";
import { GroupCard, OpenSetCard } from "@/components/home/cards";
import { ChooseBank } from "@/components/home/ChooseBank";
import { Hero } from "@/components/home/Hero";
import { heroSlides } from "@/components/home/heroSlides";
import { RecentPanel } from "@/components/home/RecentPanel";
import { ScorePanel } from "@/components/home/ScorePanel";
import { setLabel } from "@/components/home/setLabel";
import { Shelf } from "@/components/home/Shelf";
import { TopicMap } from "@/components/home/TopicMap";
import { PoolSwitch } from "@/components/practice/PoolSwitch";
import { SceneHead } from "@/components/SceneHead";
import { TopicCard } from "@/components/topic/TopicCard";
import { getBank, getMyActivity, getMyHome, getMyOverview, getMyProgress, listBanks, resolveStudyBank } from "@/lib/api";
import { allTopicsHref, drillHref } from "@/lib/drillSpec";
import { studyGroups } from "@/lib/studyGroups";

export const revalidate = 0;

/**
 * 首页：接着做什么 → 现在考怎么样、最近练了多少 → 做到一半的、先补的 → 整个题库的样子。只讲正在学的这一个题库。
 *
 * 是哪个题库由后端定（GET /me/bank），⛔ 前端不自己猜 —— iOS 与网页必须看到同一个。
 * 挑哪几个考点、什么次序也由后端定（GET /me/home）。
 */
export default async function HomePage() {
  const [t, dash, mode, locale, slug] = await Promise.all([getTranslations("home"), getTranslations("dash"), getTranslations("mode"), getLocale(), resolveStudyBank()]);
  if (!slug) return <ChooseBank t={t} banks={await listBanks()} />;

  const [bank, home, progress, activity, overview] = await Promise.all([
    getBank(slug), getMyHome(slug), getMyProgress(slug), getMyActivity("30d", slug), getMyOverview(),
  ]);
  const kit = {
    // 考纲树不给：只有一个考点的分组会把考点叫成分组的名字
    meta: { ...bank.meta, topicTree: undefined },
    locale,
    t: dash as never,
    mode: mode as never,
  };
  const slides = heroSlides(t, bank, locale, home.highlights, kit);
  const first = studyGroups(bank)[0];
  const card = { slug, bankLocale: bank.locale };
  const more = { href: allTopicsHref(slug), label: t("allTopics") };
  const groups = home.map.groups.filter((g) => g.name && g.tagIds?.length);
  const { reinforce, openSets, unstarted, map } = home;

  return (
    <>
      {slides.length > 0 ? <Hero slides={slides} /> : (
        <SceneHead title={bank.meta.shortName ?? bank.name}>
          {first && <Link href={drillHref(slug, first.ctx, { via: "home" })} className="btn mt-4">{t("start")}</Link>}
        </SceneHead>
      )}

      <PoolSwitch pool={home.practicePool} hint />
      <div className="home-panels">
        <ScorePanel t={t} estimate={progress.estimate} passGrade={progress.passGrade} />
        <RecentPanel t={t} locale={locale} activity={activity} streakDays={overview.streakDays} />
      </div>

      {openSets.length > 0 && (
        <Shelf title={t("openSets")}>
          {openSets.map((set, i) => <li key={i} className="shelf-wide"><OpenSetCard t={t} slug={slug} set={set} label={setLabel(set, kit)} /></li>)}
        </Shelf>
      )}
      {reinforce.topics.length > 0 && (
        <Shelf title={t(`reinforce_${reinforce.basis}`)} note={t(`reinforceNote_${reinforce.basis}`)} more={more}>
          {reinforce.topics.map((topic, i) => <li key={i} className="shelf-ranked"><b className="display" aria-hidden>{i + 1}</b><TopicCard {...card} topic={topic} /></li>)}
        </Shelf>
      )}
      {map.groups.length > 0 && <TopicMap {...card} t={t} locale={locale} map={map} />}
      {unstarted.length > 0 && (
        <Shelf title={t("unstarted")} more={more}>
          {unstarted.map((topic, i) => <li key={i} className="shelf-topic"><TopicCard {...card} topic={topic} /></li>)}
        </Shelf>
      )}
      {groups.length > 0 && (
        <section className="home-section">
          <div className="section-head"><h2>{t("byGroup")}</h2></div>
          <div className="group-cards">{groups.map((g, i) => <GroupCard key={i} t={t} slug={slug} group={g} />)}</div>
        </section>
      )}
    </>
  );
}
