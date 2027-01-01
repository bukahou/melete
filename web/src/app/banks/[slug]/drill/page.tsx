import { notFound } from "next/navigation";
import { getLocale, getTranslations } from "next-intl/server";
import { BookmarkToggle } from "@/components/BookmarkToggle";
import { Explanation } from "@/components/quiz/Explanation";
import { Quiz } from "@/components/quiz/Quiz";
import { QuizBar } from "@/components/quiz/QuizBar";
import { Rationale } from "@/components/quiz/Rationale";
import { EmptySet, RoundSummary } from "@/components/quiz/RoundEnd";
import { needsSourceNotice } from "@/i18n/locales";
import { ApiError, getBank, getQuestion, listAxisTags, listQuestions } from "@/lib/api";
import { describeContext } from "@/lib/drillLabel";
import { contextFromSearch, drillHref, isShrinking, listParams, setHref } from "@/lib/drillSpec";
import { splitRationales } from "@/lib/quiz/claims";
import type { QuizNav } from "@/lib/quiz/actions";
import { loadRound } from "@/lib/round";

type Search = Record<string, string | string[] | undefined>;

/**
 * 做题页。每题一次页面导航，位置全在地址里：可分享、可后退、刷新不丢进度。
 *
 * 做哪一批题（出处）怎么从地址里读、取题条件怎么拼，全在 drillSpec 一处。
 * 走过最后一题是这一轮的小结；一道都没有时照实说是哪一种没有。
 */
export default async function DrillPage({ params, searchParams }: {
  params: Promise<{ slug: string }>; searchParams: Promise<Search>;
}) {
  const { slug } = await params;
  const sp = await searchParams;
  const [t, dash, modeT, locale] = await Promise.all([getTranslations("quiz"), getTranslations("dash"), getTranslations("mode"), getLocale()]);
  const index = Math.max(0, Number(sp.i ?? 0) || 0);
  const done = Math.max(0, Number(sp.done ?? 0) || 0);
  const context = contextFromSearch(sp);

  let page, bank, tags;
  try {
    [page, bank, tags] = await Promise.all([
      listQuestions(slug, { ...listParams(context), limit: 1, offset: index }), getBank(slug), listAxisTags(slug),
    ]);
  } catch (e) {
    if (e instanceof ApiError && e.status === 404) notFound();
    throw e;
  }
  const label = describeContext(context, { meta: bank.meta, tags, locale, t: (k, v) => dash(k as never, v as never), mode: modeT as never });

  // 退出：从题目列表点进来的回到那张列表，其他回首页
  const exit = context.mode === "year" || context.mode === "domain" ? setHref(slug, context) : "/";
  const shrinking = isShrinking(context);
  const mode = listParams(context).mode;
  // done = 本轮已经做了几题。会缩短的集合里 i 恒为 0，进度只能靠它；
  // 它也让「下一题」的地址与当前的不同 —— 一样的话 Next 认为没有跳转，点了没反应
  const linkTo = (i: number, answered?: number) => drillHref(slug, context, { i, done: answered });

  if (page.items.length === 0) {
    return (
      <>
        <QuizBar exit={exit} />
        {!shrinking && page.total > 0
          ? <RoundSummary slug={slug} context={context} label={label} tags={tags} />
          : <EmptySet slug={slug} mode={mode} finished={page.total > 0} />}
      </>
    );
  }

  const [q, round] = await Promise.all([getQuestion(page.items[0].id), loadRound(slug, context, page.total)]);
  const nav: QuizNav = {
    prevHref: index > 0 ? linkTo(index - 1) : undefined,
    // 按顺序的集合在最后一题也往前走一步：那里是小结。会缩短的集合没有下一题就不给
    skipHref: index + 1 < page.total || !shrinking ? linkTo(index + 1, done) : undefined,
    // 会缩短的集合总是给，哪怕是最后一题：答完回到队首，那里会说「都做完了」。不给就没有出口了
    nextHref: shrinking ? linkTo(0, done + 1) : undefined,
    // 错题答错了还在集合里：后面还有就往后走一题；没有了就从头再来（done 加一，地址才与现在不同）
    stayedHref: mode === "wrong" ? index + 1 < page.total ? linkTo(index + 1, done) : linkTo(0, done + 1) : undefined,
    shrinking,
    last: index + 1 >= page.total,
  };
  // 会缩短的集合：做完的离开了，剩下的才在 total 里；两边加起来才是一直往前走的进度
  const at = shrinking ? done + index + 1 : index + 1;
  const of = shrinking ? done + page.total : page.total;
  const { dispute, others } = splitRationales(q.claims);
  const query = linkTo(0).split("?")[1] ?? "";

  return (
    <>
      <QuizBar exit={exit} progress={{ at, of, label: t("progress", { at, of }) }}>
        <BookmarkToggle key={q.id} questionId={q.id} initial={q.bookmarked ?? false} look="bar" />
      </QuizBar>
      <Quiz
        key={`${q.id}-${index}-${done}`}
        slug={slug} context={context} nav={nav} externalNo={q.externalNo}
        question={{
          id: q.id, stem: q.stem, choices: q.choices, pickCount: q.pickCount, claims: q.claims, reference: q.reference ?? null, terms: q.terms,
          topics: q.tags.filter((x) => x.type === "topic").map((x) => ({ id: x.id, name: x.name, href: setHref(slug, { mode: "domain", tagIds: [x.id] }) })),
        }}
        round={{ label, state: round, index, done, left: page.total, refresh: round && `/banks/${slug}/drill/round?${query}&total=${page.total}` }}
        // 没有请求的语言的译文时明说，⛔ 不静默把原文当译文端上来
        notice={needsSourceNotice(q.sourceLocale, locale, q.localized) && <p className="note mb-4">{t("sourceFallback")}</p>}
        dispute={dispute && <Rationale title={t("whyNot", { source: t(`source_${dispute.against}`) })} claim={dispute.claim} />}
        explanation={(q.explanation || others.length > 0) && <Explanation slug={slug} explanation={q.explanation} rationales={others} tags={q.tags} />}
      />
    </>
  );
}
