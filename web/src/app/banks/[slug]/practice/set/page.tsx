import { notFound, redirect } from "next/navigation";
import Link from "next/link";
import { getLocale, getTranslations } from "next-intl/server";
import { Play } from "lucide-react";
import { MarkLegend } from "@/components/MarkLegend";
import { PillNav } from "@/components/PillNav";
import { doneSentence } from "@/components/practice/doneSentence";
import { QuestionGrid } from "@/components/practice/QuestionGrid";
import { QuestionList } from "@/components/QuestionList";
import { SceneHead } from "@/components/SceneHead";
import { getBank, listAxisTags, listQuestions, listQuestionStatuses } from "@/lib/api";
import { orNotFound } from "@/lib/bankPage";
import { tagTypeLabel } from "@/lib/claims";
import { describeContext } from "@/lib/drillLabel";
import { contextFromSearch, drillHref, lessonHref, listParams, parseOrigin, setBackHref, setHref, topicHref } from "@/lib/drillSpec";
import { GRID_PAGE, gridPageOf, gridPages } from "@/lib/gridPage";
import { bandStats, bandsByDomain, cellsOfMarks, cellsOfSet, marksOf, topicLookup, toQuestionItem } from "@/lib/questionSet";
import { hasSessions } from "@/lib/studyGroups";

export const revalidate = 0;

/**
 * 一批题目：「历年 / 分组」的一组、一个考纲域点进来先到这里 —— 上面一格一道题，下面列出题干，点哪题从哪题开始。
 *
 * 第 i 行 = 做题页的第 i 题，格子也是（停用的题只占格，不在这批题里）：同一个出处、同一个 listParams、同一个排序（后端定），⛔ 这里不自己排序、不自己过滤 ——
 * 否则点第 5 行进去做的是另一道题，而且不报错。题多的分段看，一段 GRID_PAGE 题（p 是第几段，从 1 数）。
 */
export default async function SetPage({ params, searchParams }: {
  params: Promise<{ slug: string }>; searchParams: Promise<Record<string, string | string[] | undefined>>;
}) {
  const [{ slug }, sp] = await Promise.all([params, searchParams]);
  const ctx = contextFromSearch(sp);
  const origin = parseOrigin(sp.via);
  // 只有这两种入口有列表页；别的出处（随机、自选条件…）各有各的页，术语的在用语集里
  if ((ctx.mode !== "year" && ctx.mode !== "domain") || ctx.termId) notFound();
  if (ctx.lesson) redirect(lessonHref(slug, ctx.lesson)); // 一课的题目就在「按课练」里
  const query = listParams(ctx);
  const [t, dash, modeT, locale, bank, tags, set] = await Promise.all([
    getTranslations("practice"), getTranslations("dash"), getTranslations("mode"), getLocale(),
    orNotFound(getBank(slug)), orNotFound(listAxisTags(slug)), orNotFound(listQuestionStatuses(slug, query, { withRetired: ctx.mode === "year" })),
  ]);
  const byId = new Map(tags.map((x) => [x.id, x]));
  // 单个考点有自己的页面
  const only = ctx.mode === "domain" && ctx.tagIds?.length === 1 ? byId.get(ctx.tagIds[0]) : undefined;
  if (only?.type === "topic") redirect(topicHref(slug, { tagIds: [only.id] }));
  // 这一批里一道精选都没有：照旧给全部的题
  if (set.total === 0 && ctx.featuredOnly) redirect(setHref(slug, { ...ctx, featuredOnly: undefined }, origin));
  if (set.total === 0) notFound();

  const page = gridPageOf(sp.p, set.total, set.firstUnseenOffset);
  const from = page * GRID_PAGE;
  const { items } = await listQuestions(slug, { ...query, limit: GRID_PAGE, offset: from, fresh: true });
  const topicOf = topicLookup(tags);
  const rows = items.map((it, i) => ({ it, at: from + i, domain: it.tagIds.find((id) => byId.get(id)?.type === "domain") }));
  const bands = bandsByDomain(rows, (r) => r.domain);
  const bandText = (of: typeof rows) => {
    const s = bandStats(of.map((r) => r.it.lastCorrect));
    return t("setBandStat", { answered: s.answered, total: s.total, rate: s.rate == null ? "—" : `${s.rate}%` });
  };

  const label = describeContext(ctx, { meta: bank.meta, tags, locale, t: (k, v) => dash(k as never, v as never), mode: modeT as never });
  const way = ctx.mode === "year" ? t(hasSessions(bank) ? "wayYear" : "wayGroup") : tagTypeLabel(bank.meta, "domain", locale);
  const via = origin && (`set:${origin}` as const);
  const pages = gridPages(set.total);
  const here = setHref(slug, ctx, origin);
  return (
    <>
      <SceneHead back={{ href: setBackHref(slug, ctx, origin), label: way }} cover={items[0] && topicOf(items[0])?.cover} title={label}
                 count={t("questionTotal", { n: set.total })} sub={doneSentence(t, set)}>
        <Link href={drillHref(slug, ctx, { i: set.firstUnseenOffset, via })} className="btn">
          <Play size={15} fill="currentColor" strokeWidth={0} aria-hidden />{t(set.answered === 0 ? "start" : set.firstUnseenOffset != null ? "goOn" : "again")}
        </Link>
      </SceneHead>
      <section className="home-section">
        <div className="section-head"><h2>{t("choose")}</h2><MarkLegend inHead current={set.firstUnseenOffset != null} retired={set.items.some((q) => q.retired)} /></div>
        {pages.length > 0 && <PillNav label={t("gridPages")} items={pages.map((x) => ({ href: `${here}&p=${x.page + 1}`, label: t("gridPage", x), current: x.page === page }))} />}
        {/* 按题号分的组写原来的题号，停用的题占着自己的格；跨组的集合写是第几题 */}
        <QuestionGrid slug={slug} context={ctx} via={via} current={set.firstUnseenOffset}
                      cells={ctx.mode === "year" ? cellsOfSet(set, page) : cellsOfMarks(marksOf(set), from)} />
      </section>
      {bands.map((b, i) => (
        <section key={i} className="home-section">
          <div className="section-head"><h2>{(b.domain != null && byId.get(b.domain)?.name) || t("questionsTitle")}</h2><small className="num">{bandText(b.rows)}</small></div>
          <QuestionList slug={slug} context={ctx} items={b.rows.map((r) => toQuestionItem(r.it, topicOf))} start={b.rows[0].at} via={via} />
        </section>
      ))}
    </>
  );
}
