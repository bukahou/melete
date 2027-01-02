import Link from "next/link";
import { ChevronRight } from "lucide-react";
import { useTranslations } from "next-intl";
import type { DrillContext, QuestionStatusSet } from "@/lib/claims";
import { drillHref, setHref } from "@/lib/drillSpec";
import { doneSentence } from "./doneSentence";

const MARK_CLASS = { true: "right", false: "wrong", undefined: undefined };

/**
 * 一组题（一段题号，或一份考卷）：大字是第几组，一个点一道题。一张卡两个去处：
 *   整张卡 → 这一组的题目；下面的字 → 直接做，从第一道没做过的开始，都做过了就从第 1 题。
 * 停用的题占着自己的点，画成一条短线，不在合计里。
 * 第一道没做过的是第几道由接口给（firstUnseenOffset），⛔ 这里不数。
 */
export function SetTile({ slug, context, title, named, range, set }: {
  slug: string; context: DrillContext; title: string; /** 有名字的（一份考卷），不是数字 */ named?: boolean; range: string; set: QuestionStatusSet;
}) {
  const t = useTranslations("practice");
  const { total, answered, wrong } = set;
  const action = t(answered === 0 ? "start" : set.firstUnseenOffset != null ? "goOn" : "again");
  return (
    <li className="set-tile">
      {/* 这个链接盖住整张卡，点上也点得到；下面的字浮在它上面 */}
      <Link href={setHref(slug, context)} prefetch={false} className={`set-open display num ${named ? "named" : ""}`} aria-label={t("openSet", { set: named ? title : range })}>{title}</Link>
      <small className="num">{named || <span>{range}</span>}<span>{answered === 0 ? t("partNone", { total }) : doneSentence(t, set)}</span></small>
      <div role="img" aria-label={t("cells", { total, answered, wrong })} className="cells">
        {set.items.map((q) => <i key={q.id} className={q.retired ? "retired" : MARK_CLASS[String(q.lastCorrect) as "true"]} />)}
      </div>
      <Link href={drillHref(slug, context, { i: set.firstUnseenOffset, via: "year" })} prefetch={false} className="text-link"
            aria-label={t("buttonFor", { action, group: named ? title : range })}>
        {action}<ChevronRight size={15} aria-hidden />
      </Link>
    </li>
  );
}
