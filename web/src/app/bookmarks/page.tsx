import Link from "next/link";
import { redirect } from "next/navigation";
import { getTranslations } from "next-intl/server";
import { BookmarkList } from "@/components/BookmarkList";
import { listQuestions, resolveStudyBank, summarizeQuestions } from "@/lib/api";
import type { DrillContext } from "@/lib/claims";
import { drillHref, listParams, practiceHref } from "@/lib/drillSpec";
import { LIST_PAGE, toQuestionItem } from "@/lib/questionSet";

export const revalidate = 0;

const CONTEXT: DrillContext = { mode: "pick", status: "bookmarked" };

/** 书签：正在学的题库里收藏了的题。与自选条件里的「收藏」是同一个集合。没有正在学的题库就回首页（那里会引导去选）。 */
export default async function BookmarksPage() {
  const slug = await resolveStudyBank();
  if (!slug) redirect("/");
  const params = listParams(CONTEXT);
  const [t, sum, page] = await Promise.all([getTranslations("bookmarks"), summarizeQuestions(slug, params), listQuestions(slug, { ...params, limit: LIST_PAGE, fresh: true })]);
  const { total, wrong } = sum;

  return (
    <>
      <header className="page-head">
        <div>
          <h1>{t("title")}</h1>
          <p>{total === 0 ? t("subEmpty") : wrong > 0 ? t("sub", { n: total, wrong }) : t("subNoWrong", { n: total })}</p>
        </div>
        {total > 0 && <Link href={drillHref(slug, CONTEXT, { via: "bookmarks" })} className="btn">{t("redo")}</Link>}
      </header>
      {page.total > 0 ? (
        <BookmarkList slug={slug} context={CONTEXT} initial={page.items.map((q) => toQuestionItem(q))} total={page.total} />
      ) : (
        <div className="empty-box">
          <b>{t("empty")}</b>{t("emptyHint")}
          <div className="mt-5"><Link href={practiceHref(slug, "year")} className="btn">{t("go")}</Link></div>
        </div>
      )}
    </>
  );
}
