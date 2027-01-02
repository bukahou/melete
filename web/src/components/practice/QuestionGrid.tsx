import Link from "next/link";
import { useTranslations } from "next-intl";
import type { DrillContext } from "@/lib/claims";
import { drillHref, type Via } from "@/lib/drillSpec";
import { GRID_PAGE } from "@/lib/gridPage";

/**
 * 数字格：一格一道题，点哪格从哪题开始做。
 *
 * marks 一个字一道题（y 上次对、x 上次错、- 没做过），第 i 个字就是 context 这个集合的第 i 题；from 是这一段从第几题起。
 * numbers：格子上写原来的题号（按题号分的组）；没给就写是这个集合里的第几题。
 */
export function QuestionGrid({ slug, context, via, marks, from = 0, current, numbers }: {
  slug: string; context: DrillContext; via?: Via; marks: string; from?: number; current?: number; numbers?: readonly number[];
}) {
  const t = useTranslations("practice");
  const say = { y: t("lastRight"), x: t("lastWrong"), "-": t("lastNone") };
  return (
    <ol className="question-grid num">
      {[...marks.slice(from, from + GRID_PAGE)].map((mark, i) => {
        const at = from + i;
        const n = numbers?.[at] ?? at + 1;
        return (
          // ⛔ 不预取：一屏一百格
          <li key={at}>
            <Link href={drillHref(slug, context, { i: at, via })} prefetch={false} data-mark={mark} data-here={at === current || undefined}
                  aria-label={t(at === current ? "gridCellHere" : "gridCell", { n, state: say[mark as keyof typeof say] })}>{n}</Link>
          </li>
        );
      })}
    </ol>
  );
}
