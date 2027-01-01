import Link from "next/link";
import { ChevronRight } from "lucide-react";
import { useTranslations } from "next-intl";
import type { DrillContext, QuestionStatusSet, SetSummary } from "@/lib/claims";
import { drillHref, setHref } from "@/lib/drillSpec";
import { QuestionCells } from "./QuestionCells";

/**
 * 一组题（一段题号，或一份考卷）：一行里两个去处。
 *   组名连同格子 → 这一组的题目列表；按钮 → 直接做，从第一道没做过的开始，都做过了就从第 1 题。
 * 第一道没做过的是第几道由接口给（firstUnseenOffset），⛔ 这里不数。
 */
export function GroupRow({ slug, context, title, range, set }: {
  slug: string; context: DrillContext; title: string; range?: string; set: QuestionStatusSet;
}) {
  const t = useTranslations("practice");
  const action = t(set.answered === 0 ? "start" : set.firstUnseenOffset != null ? "goOn" : "again");
  return (
    <li className="group-row">
      {/* 这个链接盖住整行，格子上也点得到；按钮浮在它上面 */}
      <Link href={setHref(slug, context)} prefetch={false} className="group-open">
        <strong>{title}<ChevronRight size={16} strokeWidth={1.7} aria-hidden /></strong>
        {range && <span>{range}</span>}
        <span className="sr-only">{t("openList")}</span>
      </Link>
      <QuestionCells set={set} />
      <span className="group-stat">{groupStat(t, set)}</span>
      <Link href={drillHref(slug, context, { i: set.firstUnseenOffset, via: "year" })} prefetch={false} className="btn-quiet"
            aria-label={t("buttonFor", { action, group: title })}>
        {action}
      </Link>
    </li>
  );
}

type T = ReturnType<typeof useTranslations<"practice">>;

const groupStat = (t: T, s: SetSummary) =>
  s.answered === 0 ? t("statNone") : s.wrong > 0 ? t("statWrong", { answered: s.answered, wrong: s.wrong }) : t("statAllRight", { answered: s.answered });
