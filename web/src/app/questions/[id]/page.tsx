import { notFound } from "next/navigation";
import { getTranslations } from "next-intl/server";
import { BookmarkToggle } from "@/components/BookmarkToggle";
import { Page } from "@/components/Page";
import { Explanation } from "@/components/quiz/Explanation";
import { OptionReview } from "@/components/quiz/Options";
import { QuestionTopics } from "@/components/quiz/QuestionTopics";
import { Rationale } from "@/components/quiz/Rationale";
import { SayTable } from "@/components/quiz/SayTable";
import { ApiError, getQuestion } from "@/lib/api";
import { setHref } from "@/lib/drillSpec";
import { splitRationales } from "@/lib/quiz/claims";

// 页面内容随请求的语言变，而地址里没有语言：静态缓存会把一种语言的结果给所有人
export const revalidate = 0;

/** 只看一道题：不作答，答案、各方说法与解析都摊开。从用语集的出题历史点进来。 */
export default async function QuestionPage({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  const t = await getTranslations("quiz");
  let q;
  try {
    q = await getQuestion(Number(id));
  } catch (e) {
    if (e instanceof ApiError && e.status === 404) notFound();
    throw e;
  }
  const { dispute, others } = splitRationales(q.claims);
  const topics = q.tags.filter((x) => x.type === "topic").map((x) => ({ id: x.id, name: x.name, href: setHref(q.bankSlug, { mode: "domain", tagIds: [x.id] }) }));

  return (
    // ⛔ 没有返回箭头：从哪儿都能进来，写死一个去处会把人带到他没来过的地方
    <Page title={t("externalNo", { no: q.externalNo })} back={false} width="wide"
          actions={<BookmarkToggle questionId={q.id} initial={q.bookmarked ?? false} look="button" />}>
      {(q.dataIssue || (q.warnings?.length ?? 0) > 0) && (
        <div className="note note-warn mb-6">
          <b className="block font-semibold text-ink">{t("dataIssue")}</b>
          {q.dataIssue}
          {q.warnings?.map((w) => <span key={w} className="block">{w}</span>)}
        </div>
      )}
      <div className="grid gap-10 lg:grid-cols-[minmax(0,1fr)_320px] lg:gap-12">
        <article className="min-w-0">
          <p className="verdict">{q.pickCount > 1 ? t("multi", { n: q.pickCount }) : t("single")}</p>
          <p className="stem">{q.stem}</p>
          <OptionReview choices={q.choices} answer={q.reference?.answer} />
          {(q.explanation || others.length > 0) && (
            <div className="explanation"><Explanation slug={q.bankSlug} explanation={q.explanation} rationales={others} tags={q.tags} /></div>
          )}
        </article>
        <aside className="grid min-w-0 content-start gap-8">
          <SayTable claims={q.claims} choices={q.choices}>
            {dispute && <Rationale title={t("whyNot", { source: t(`source_${dispute.against}`) })} claim={dispute.claim} />}
          </SayTable>
          <QuestionTopics slug={q.bankSlug} terms={q.terms} topics={topics} />
        </aside>
      </div>
    </Page>
  );
}
