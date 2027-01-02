import Link from "next/link";
import { notFound, redirect } from "next/navigation";
import { getLocale, getTranslations } from "next-intl/server";
import { Play } from "lucide-react";
import { HeroFrame } from "@/components/cover/HeroFrame";
import { Shelf } from "@/components/home/Shelf";
import { nameLang } from "@/components/home/text";
import { LocalTime } from "@/components/LocalTime";
import { MarkLegend } from "@/components/MarkLegend";
import { PillNav } from "@/components/PillNav";
import { PoolSwitch } from "@/components/practice/PoolSwitch";
import { QuestionGrid } from "@/components/practice/QuestionGrid";
import { QuestionList } from "@/components/QuestionList";
import { TopicCard } from "@/components/topic/TopicCard";
import { getBank, getTopic, listQuestions } from "@/lib/api";
import { orNotFound } from "@/lib/bankPage";
import type { DrillContext, TopicPage as TopicData } from "@/lib/claims";
import { drillHref, inPool, listParams, sectionHref, topicHref } from "@/lib/drillSpec";
import { glossaryHref } from "@/lib/glossary";
import { GRID_PAGE, gridPageOf, gridPages } from "@/lib/gridPage";
import { cellsOfMarks, toQuestionItem } from "@/lib/questionSet";

export const revalidate = 0;

/** 标签 id 只有数字；别的写法不用问接口，就是没有这个考点。 */
const TAG_ID = /^\d{1,18}$/;

/**
 * 一个考点：大图上是它的说明和做到哪了，下面是每道题、资料、这里的术语、同类的其他考点。
 * 从第几题接着做、哪些算同类都由接口定。题多的分段看（p 是第几段，从 1 数）。
 */
export default async function TopicPage({ params, searchParams }: {
  params: Promise<{ slug: string; tagId: string }>; searchParams: Promise<{ p?: string | string[] }>;
}) {
  const [{ slug, tagId }, { p }] = await Promise.all([params, searchParams]);
  if (!TAG_ID.test(tagId)) notFound();
  const [t, practice, locale, bank, data] = await Promise.all([
    getTranslations("topic"), getTranslations("practice"), getLocale(), orNotFound(getBank(slug)), orNotFound(getTopic(slug, tagId)),
  ]);
  if (!data.topic.tagIds.includes(Number(tagId))) redirect(topicHref(slug, data.topic)); // 并进别的考点了：换成现在的地址
  const { topic, summary, groupName, next, wrong, siblings } = data;
  // 要练的那批题：全部的，或只有精选 —— 接口给的 next 是哪一种，格子与题目就是哪一种
  const featuredOnly = next.context.featuredOnly ?? false;
  const set: DrillContext = inPool({ mode: "domain", tagIds: topic.tagIds }, { featuredOnly });
  const marks = data.practiceMarks ?? topic.marks ?? "";
  const current = next.kind === "resume" ? next.offset : undefined;
  const page = gridPageOf(p, marks.length, current);
  const from = page * GRID_PAGE;
  const { items } = await listQuestions(slug, { ...listParams(set), limit: GRID_PAGE, offset: from, fresh: true });
  const pages = gridPages(marks.length);
  const here = topicHref(slug, topic);
  return (
    <>
      <HeroFrame cover={topic.cover} title={topic.name} lang={nameLang(topic.localized, locale, bank.locale)} summary={summary} facts={topicFacts(t, topic)}
                 eyebrow={<Link href={sectionHref(slug, topic.sectionId)}>{groupName ?? practice("wayTopic")}</Link>}
                 actions={<>
                   <Link href={drillHref(slug, next.context, { i: next.offset, via: "topic" })} className="btn">
                     <Play size={15} fill="currentColor" strokeWidth={0} aria-hidden />{t(`next_${next.kind}`, { n: next.offset + 1 })}
                   </Link>
                   {wrong.count > 0 && <Link href={drillHref(slug, wrong.context, { via: "topic" })} className="btn-quiet">{t("redoWrong", { n: wrong.count })}</Link>}
                 </>} />
      <PoolSwitch pool={{ featuredOnly, featuredCount: data.featuredCount ?? 0, questionCount: topic.questionCount }} />
      <div className="topic-split">
        <div>
          <section>
            <div className="section-head"><h2>{practice("choose")}</h2><MarkLegend inHead current={current != null} /></div>
            {pages.length > 0 && <PillNav label={practice("gridPages")} items={pages.map((x) => ({ href: `${here}?p=${x.page + 1}`, label: practice("gridPage", x), current: x.page === page }))} />}
            <QuestionGrid slug={slug} context={set} via="topic" cells={cellsOfMarks(marks, from)} current={current} />
          </section>
          <section className="home-section">
            <div className="section-head"><h2>{practice("questionsTitle")}</h2></div>
            {/* 换一段就是另一批题：展开过的那些不留着 */}
            <QuestionList key={`${featuredOnly}-${page}`} slug={slug} context={set} via="topic" start={from} items={items.map((q) => toQuestionItem(q))} ofOneTopic />
          </section>
        </div>
        <aside>
          <section className="panel">
            <h2>{t("facts")}</h2>
            <dl className="fact-rows">
              {groupName && <div><dt>{t("factGroup")}</dt><dd>{groupName}</dd></div>}
              <div><dt>{t("factShare")}</dt><dd className="num">{data.sharePercent}%</dd></div>
              <div><dt>{t("factStanding")}</dt><dd>{t(`standing_${topic.standing ?? "unseen"}`)}</dd></div>
              <div><dt>{t("factLast")}</dt><dd>{data.lastAt ? <LocalTime iso={data.lastAt} /> : t("factNever")}</dd></div>
            </dl>
          </section>
          <TopicTerms t={t} slug={slug} data={data} locale={locale} bankLocale={bank.locale} />
        </aside>
      </div>
      {siblings.length > 0 && (
        <Shelf title={t("siblings", { group: groupName ?? "" })} more={{ href: sectionHref(slug, topic.sectionId), label: t("siblingsMore") }}>
          {siblings.map((x) => <li key={x.tagIds[0]} className="shelf-topic"><TopicCard slug={slug} topic={x} bankLocale={bank.locale} /></li>)}
        </Shelf>
      )}
    </>
  );
}

type TopicT = Awaited<ReturnType<typeof getTranslations<"topic">>>;

function topicFacts(t: TopicT, { questionCount, seenCount, wrongCount, rate }: TopicData["topic"]): React.ReactNode[] {
  if (seenCount === 0) return [t("questionTotal", { n: questionCount }), t("notStarted")];
  return [
    ...(rate != null ? [t.rich("rate", { rate, b: (c) => <b key="rate">{c}</b> })] : []),
    t("seenOf", { seen: seenCount, count: questionCount }),
    t(wrongCount > 0 ? "stillWrong" : "noneWrong", { n: wrongCount }),
  ];
}

/** 这个考点的题里出现过的术语，考得多的在前。一个都没有就整块不出现。 */
function TopicTerms({ t, slug, data: { terms, termCount, termCategory }, locale, bankLocale }: { t: TopicT; slug: string; data: TopicData; locale: string; bankLocale: string }) {
  if (terms.length === 0) return null;
  return (
    <section className="panel term-rows">
      <h2>{t("terms")}</h2>
      {terms.map((x) => (
        <Link key={x.id} href={`/banks/${slug}/glossary/${x.id}`} prefetch={false}>
          <strong lang={nameLang(x.localized, locale, bankLocale)}>{x.name}</strong><span className="num">{t("questionTotal", { n: x.questionCount })}</span>
        </Link>
      ))}
      {termCategory && termCount > terms.length && <Link href={glossaryHref(slug, { c: termCategory })} className="text-link">{t("termsAll", { n: termCount })}</Link>}
    </section>
  );
}
