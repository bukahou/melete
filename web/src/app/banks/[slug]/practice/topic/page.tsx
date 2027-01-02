import type { CSSProperties } from "react";
import Link from "next/link";
import { getLocale, getTranslations } from "next-intl/server";
import { nameLang } from "@/components/home/text";
import { PillNav } from "@/components/PillNav";
import { PracticePage } from "@/components/practice/PracticePage";
import { TopicCard } from "@/components/topic/TopicCard";
import { getBank, getMyPracticePool, listTopics } from "@/lib/api";
import { orNotFound } from "@/lib/bankPage";
import { allTopicsHref } from "@/lib/drillSpec";
import { parseShow, showHref, SHOWS, wallGroups } from "@/lib/topicWall";

export const revalidate = 0;

/** 全部考点：一个大类一面海报墙。上面一排挑着看，一排跳到某个大类；大类的锚点就是接口给的 sectionId。 */
export default async function TopicWallPage({ params, searchParams }: {
  params: Promise<{ slug: string }>; searchParams: Promise<{ show?: string | string[] }>;
}) {
  const [{ slug }, { show: wanted }] = await Promise.all([params, searchParams]);
  const [t, locale, bank, catalog, pool] = await Promise.all([getTranslations("practice"), getLocale(), orNotFound(getBank(slug)), orNotFound(listTopics(slug)), orNotFound(getMyPracticePool(slug))]);
  const show = parseShow(wanted);
  const wall = wallGroups(catalog, show);
  return (
    <PracticePage bank={bank} way="topic" pool={pool}>
      <div className="wall-tools">
        <PillNav label={t("showLabel")} items={SHOWS.map((s) => ({ href: showHref(slug, s), label: t(`show_${s}`, { n: catalog.counts[s] }), current: s === show }))} />
        {wall.length > 1 && (
          <nav aria-label={t("jumpLabel")} className="pills">
            {wall.map(({ group, topics }) => group.name && (
              <a key={group.sectionId} href={`#${group.sectionId}`} className="pill">
                <i aria-hidden style={{ "--hue": group.cover?.hue } as CSSProperties} />{group.name}<small className="num">{topics.length}</small>
              </a>
            ))}
          </nav>
        )}
      </div>
      {wall.length === 0 && (
        <div className="empty-box"><b>{t("showNone")}</b><Link href={allTopicsHref(slug)} className="text-link">{t("showAll")}</Link></div>
      )}
      {wall.map(({ group, topics }) => (
        <section key={group.sectionId} id={group.sectionId} className="home-section">
          <div className="section-head">
            <h2 lang={nameLang(group.localized, locale, bank.locale)}>{group.name}</h2>
            <small className="num">{show === "all" ? t("groupSize", { n: topics.length, count: group.questionCount ?? 0 }) : t("groupTopics", { n: topics.length })}</small>
          </div>
          <div className="topic-wall">{topics.map((topic) => <TopicCard key={topic.tagIds[0]} slug={slug} topic={topic} bankLocale={bank.locale} byStanding />)}</div>
        </section>
      ))}
    </PracticePage>
  );
}
