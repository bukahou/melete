import Link from "next/link";
import { redirect } from "next/navigation";
import { getTranslations } from "next-intl/server";
import { Play } from "lucide-react";
import { BookmarkList } from "@/components/BookmarkList";
import { SceneHead } from "@/components/SceneHead";
import { listBankTags, listQuestions, resolveStudyBank, summarizeQuestions } from "@/lib/api";
import type { DrillContext } from "@/lib/claims";
import { drillHref, listParams, practiceHref } from "@/lib/drillSpec";
import { LIST_PAGE, topicLookup, toQuestionItem } from "@/lib/questionSet";

export const revalidate = 0;

const CONTEXT: DrillContext = { mode: "pick", status: "bookmarked" };
/** 收藏里上次做错的。 */
const WRONG: DrillContext = { mode: "pick", status: "wrong", bookmarkedOnly: true };

/** 书签：正在学的题库里收藏了的题。与自选条件里的「收藏」是同一个集合。没有正在学的题库就回首页（那里会引导去选）。 */
export default async function BookmarksPage() {
  const slug = await resolveStudyBank();
  if (!slug) redirect("/");
  const params = listParams(CONTEXT);
  const [t, sum, page, topics] = await Promise.all([
    getTranslations("bookmarks"), summarizeQuestions(slug, params), listQuestions(slug, { ...params, limit: LIST_PAGE, fresh: true }), listBankTags(slug, "topic"),
  ]);
  const topicOf = topicLookup(topics);
  const { total, wrong } = sum;
  return (
    <>
      <SceneHead cover={page.items[0] && topicOf(page.items[0])?.cover} title={t("title")} count={total > 0 ? t("total", { n: total }) : undefined}
                 sub={total === 0 ? t("subEmpty") : wrong > 0 ? t("sub", { wrong }) : t("subNoWrong")}>
        {total > 0 && (
          <div className="flex flex-wrap gap-2.5">
            <Link href={drillHref(slug, CONTEXT, { via: "bookmarks" })} className="btn"><Play size={15} fill="currentColor" strokeWidth={0} aria-hidden />{t("redo", { n: total })}</Link>
            {wrong > 0 && <Link href={drillHref(slug, WRONG, { via: "bookmarks" })} className="btn-quiet">{t("redoWrong", { n: wrong })}</Link>}
          </div>
        )}
      </SceneHead>
      {page.total > 0 ? (
        <div className="mt-7"><BookmarkList slug={slug} context={CONTEXT} initial={page.items.map((q) => toQuestionItem(q, topicOf))} total={page.total} /></div>
      ) : (
        <div className="empty-box">
          <b>{t("empty")}</b>{t("emptyHint")}
          <div className="mt-5"><Link href={practiceHref(slug, "topic")} className="btn">{t("go")}</Link></div>
        </div>
      )}
    </>
  );
}
