import { getLocale, getTranslations } from "next-intl/server";
import { BookmarkToggle } from "@/components/BookmarkToggle";
import { Explanation } from "@/components/quiz/Explanation";
import { Quiz } from "@/components/quiz/Quiz";
import { QuizFrame } from "@/components/quiz/QuizFrame";
import { Rationale } from "@/components/quiz/Rationale";
import { EmptySet, RoundSummary } from "@/components/quiz/RoundEnd";
import { needsSourceNotice } from "@/i18n/locales";
import { getBank, getBankCurrency, getBankLessons, getMyQuestionState, getQuestion, listAxisTags, listQuestions } from "@/lib/api";
import { orNotFound } from "@/lib/bankPage";
import { describeContext } from "@/lib/drillLabel";
import { backHref, contextFromSearch, drillHref, isShrinking, listParams, parseVia, topicHref } from "@/lib/drillSpec";
import { splitRationales } from "@/lib/quiz/claims";
import type { QuizNav } from "@/lib/quiz/actions";
import { loadRound } from "@/lib/round";
import { loadTermName } from "@/lib/termSheet";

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
  const via = parseVia(sp.via);

  const [page, bank, tags, term, retired, lesson] = await orNotFound(Promise.all([
    listQuestions(slug, { ...listParams(context), limit: 1, offset: index }), getBank(slug), listAxisTags(slug),
    context.termId ? loadTermName(context.termId, locale) : undefined,
    context.retiredItem ? getBankCurrency(slug).then((c) => c.retired.find((x) => x.key === context.retiredItem)?.name) : undefined,
    context.lesson ? getBankLessons(slug).then(({ domains }) => domains.flatMap((d) => d.tasks).flatMap((x) => x.lessons).find((x) => x.key === context.lesson)?.title) : undefined,
  ]));
  const label = describeContext(context, { meta: bank.meta, tags, locale, term, retired, lesson, t: (k, v) => dash(k as never, v as never), mode: modeT as never });

  // 做的是一个考点（或一类）时用它的封面；别的集合没有自己的样子
  const coverOf = (id?: number) => tags.find((x) => x.id === id)?.cover;
  const cover = coverOf(context.tagIds?.[0] ?? context.tagId);

  const exit = backHref(slug, context, via);
  const shrinking = isShrinking(context);
  const mode = listParams(context).mode;
  // done = 本轮已经做了几题。会缩短的集合里 i 恒为 0，进度只能靠它；
  // 它也让「下一题」的地址与当前的不同 —— 一样的话 Next 认为没有跳转，点了没反应
  const linkTo = (i: number, answered?: number) => drillHref(slug, context, { i, done: answered, via });

  if (page.items.length === 0) {
    return (
      <QuizFrame exit={exit} hue={cover?.hue}>
        {!shrinking && page.total > 0
          ? <RoundSummary slug={slug} context={context} via={via} label={label} tags={tags} />
          : <EmptySet slug={slug} mode={mode} finished={page.total > 0} />}
      </QuizFrame>
    );
  }

  const [q, mine, round] = await Promise.all([getQuestion(page.items[0].id), getMyQuestionState(page.items[0].id), loadRound(slug, context, page.total)]);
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
    <Quiz
      key={`${q.id}-${index}-${done}`}
      slug={slug} context={context} nav={nav} exit={exit} externalNo={q.externalNo}
      progress={{ label, cover, at, of }}
      bookmark={<BookmarkToggle questionId={q.id} initial={mine.bookmarked} look="bar" />}
      question={{
        id: q.id, lang: q.localized ? locale : q.sourceLocale, stem: q.stem, choices: q.choices, pickCount: q.pickCount, claims: q.claims, reference: q.reference ?? null, terms: q.terms, currency: q.currency, lessons: q.lessons ?? [],
        topics: q.tags.filter((x) => x.type === "topic").map((x) => ({ id: x.id, name: x.name, href: topicHref(slug, { tagIds: [x.id] }), cover: coverOf(x.id) })),
      }}
      round={{ state: round, index, done, left: page.total, refresh: round && `/banks/${slug}/drill/round?${query}&total=${page.total}` }}
      // 没有请求的语言的译文时明说，⛔ 不静默把原文当译文端上来
      notice={needsSourceNotice(q.sourceLocale, locale, q.localized) && <p className="note mb-4">{t("sourceFallback")}</p>}
      dispute={dispute && <Rationale title={t("whyNot", { source: t(`source_${dispute.against}`) })} claim={dispute.claim} />}
      explanation={(q.explanation || others.length > 0) && <Explanation slug={slug} explanation={q.explanation} rationales={others} tags={q.tags} />}
    />
  );
}
