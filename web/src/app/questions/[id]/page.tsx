import { getLocale, getTranslations } from "next-intl/server";
import { BookmarkToggle } from "@/components/BookmarkToggle";
import { RenamedQuestionNotice, RetiredQuestionNotice } from "@/components/currency/QuestionNotice";
import { Page } from "@/components/Page";
import { Explanation } from "@/components/quiz/Explanation";
import { OptionReview } from "@/components/quiz/Options";
import { QuestionLessons, QuestionTerms, TopicChips } from "@/components/quiz/QuestionMentions";
import { Rationale } from "@/components/quiz/Rationale";
import { SayTable } from "@/components/quiz/SayTable";
import { getMyQuestionState, getQuestion } from "@/lib/api";
import { idFromPath, orNotFound } from "@/lib/bankPage";
import { topicHref } from "@/lib/drillSpec";
import { splitRationales } from "@/lib/quiz/claims";

// 页面内容随请求的语言变，而地址里没有语言：静态缓存会把一种语言的结果给所有人
export const revalidate = 0;

/** 只看一道题：不作答，答案、各方说法与解析都摊开。从用语集的出题历史点进来。 */
export default async function QuestionPage({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  const [t, locale] = await Promise.all([getTranslations("quiz"), getLocale()]);
  const no = idFromPath(id);
  const [q, mine] = await orNotFound(Promise.all([getQuestion(no), getMyQuestionState(no)]));
  const lang = q.localized ? locale : q.sourceLocale;
  const { dispute, others } = splitRationales(q.claims);
  const topics = q.tags.filter((x) => x.type === "topic").map((x) => ({ id: x.id, name: x.name, href: topicHref(q.bankSlug, { tagIds: [x.id] }), cover: x.cover }));

  return (
    // ⛔ 没有返回箭头：从哪儿都能进来，写死一个去处会把人带到他没来过的地方
    <Page title={t("externalNo", { no: q.externalNo })}
          actions={<BookmarkToggle questionId={q.id} initial={mine.bookmarked} look="button" />}>
      {(q.dataIssue || (q.warnings?.length ?? 0) > 0) && (
        <div className="note note-warn mb-6">
          <b className="block font-semibold text-ink">{t("dataIssue")}</b>
          {q.dataIssue}
          {q.warnings?.map((w) => <span key={w} className="block">{w}</span>)}
        </div>
      )}
      <RetiredQuestionNotice slug={q.bankSlug} items={q.currency?.retired ?? []} revealed />
      {topics.length > 0 && <nav className="quiz-chips mb-6" aria-label={t("topics")}><TopicChips topics={topics} /></nav>}
      <div className="grid gap-10 lg:grid-cols-[minmax(0,1fr)_320px] lg:gap-12">
        <article className="min-w-0">
          <p className={`verdict ${q.pickCount > 1 ? "multi" : ""}`}>{q.pickCount > 1 ? t("multi", { n: q.pickCount }) : t("single")}</p>
          <p className="stem" lang={lang}>{q.stem}</p>
          <OptionReview choices={q.choices} lang={lang} answer={q.reference?.answer} />
          <QuestionLessons slug={q.bankSlug} lessons={q.lessons ?? []} />
          <RenamedQuestionNotice items={q.currency?.renamed ?? []} />
          {(q.explanation || others.length > 0) && (
            <div className="explanation"><Explanation slug={q.bankSlug} explanation={q.explanation} rationales={others} tags={q.tags} /></div>
          )}
        </article>
        <aside className="grid min-w-0 content-start gap-[18px]">
          <SayTable claims={q.claims} choices={q.choices}>
            {dispute && <Rationale title={t("whyNot", { source: t(`source_${dispute.against}`) })} claim={dispute.claim} />}
          </SayTable>
          <QuestionTerms slug={q.bankSlug} terms={q.terms} />
        </aside>
      </div>
    </Page>
  );
}
