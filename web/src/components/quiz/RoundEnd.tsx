import Link from "next/link";
import { getTranslations } from "next-intl/server";
import { listQuestions } from "@/lib/api";
import type { DrillContext, Tag } from "@/lib/claims";
import { drillHref, listParams, randomStartHref, type Via } from "@/lib/drillSpec";
import { questionLabel } from "@/lib/questionSet";
import { loadRound } from "@/lib/round";
import { RoundCells } from "./RoundPanel";

/** 接口一页最多给这么多题（契约 listQuestions.limit 的上限）；也是画得下一题一格的上限。 */
const PAGE = 100;

/**
 * 一轮做完的小结：对几题、每题对错、错的那几题再做一次。
 * 按每道题最近一次作答算，⛔ 不另存「一轮」—— 学习侧只存事实。
 */
export async function RoundSummary({ slug, context, via, label, tags }: { slug: string; context: DrillContext; via?: Via; label: string; tags: Tag[] }) {
  const t = await getTranslations("quiz");
  const page = await listQuestions(slug, { ...listParams(context), limit: PAGE, offset: 0, fresh: true });
  const round = await loadRound(slug, context, page.total);
  if (!round) return null;
  const topic = new Map(tags.filter((x) => x.type === "topic").map((x) => [x.id, x.name]));
  // 题太多时只有前一页的题，列出来会让人以为只错了这些
  const wrong = round.cells ? page.items.map((q, i) => ({ q, i })).filter(({ q }) => q.lastCorrect === false) : [];
  const again = context.mode === "random"
    ? randomStartHref(slug, context.count ?? 10, context.featuredOnly) // 再来一轮 = 换一批题
    : drillHref(slug, context, { via });

  return (
    <main className="quiz-end">
      <p className="text-muted">{t("endOf", { label })}</p>
      <p className="quiz-score display num">{round.correct}<small> / {t("endTotal", { n: round.total })}</small></p>
      <h1 className="text-[1.5rem] font-black leading-[1.4] md:text-[1.875rem]">
        {round.cells ? wrong.length > 0 ? t("endWrong", { n: wrong.length }) : t(round.answered === round.total ? "endAllRight" : "endNoWrong") : t("endDone")}
      </h1>
      <p className="mt-1.5 text-[0.84rem] text-muted">{t("endNote", { total: round.total, answered: round.answered })}</p>
      {round.cells && <RoundCells cells={round.cells} label={t("endCells", { total: round.total, answered: round.answered, correct: round.correct })} />}
      {wrong.length > 0 && (
        <div className="redo-list mb-8">
          {wrong.map(({ q, i }) => (
            <Link key={q.id} href={drillHref(slug, context, { i, via })}>
              <b>{i + 1}</b><span>{questionLabel(q.tagIds, (id) => topic.get(id), q.stem)}</span><em>{t("redoOne")}</em>
            </Link>
          ))}
        </div>
      )}
      <div className="mt-8 flex flex-wrap gap-3.5">
        <Link href={again} className="btn">{t(context.mode === "random" ? "againRandom" : "again")}</Link>
        <Link href="/" className="btn-quiet">{t("home")}</Link>
      </div>
    </main>
  );
}

/**
 * 一道题都没有。同一个空结果，从不同入口来意思完全相反，⛔ 不共用一句话：
 * 复习、错题做空了是好事；筛选没有匹配到是条件太窄。finished = 集合里有题，只是已经走到最后。
 */
export async function EmptySet({ slug, mode, finished }: { slug: string; mode?: string; finished: boolean }) {
  const t = await getTranslations("quiz");
  const why = finished ? "emptyLast" : mode === "due" ? "emptyDue" : mode === "wrong" ? "emptyWrong" : mode === "unseen" ? "emptyUnseen" : "emptyFilter";
  return (
    <main className="quiz-end">
      <div className="empty-box">
        <b>{t(why)}</b>
        {t(`${why}Hint`)}
        <div className="mt-5 flex flex-wrap justify-center gap-3">
          {why === "emptyDue" && <Link href={`/banks/${slug}/drill?mode=unseen`} className="btn">{t("goUnseen")}</Link>}
          <Link href="/" className="btn-quiet">{t("home")}</Link>
        </div>
      </div>
    </main>
  );
}
