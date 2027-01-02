import Link from "next/link";
import { useTranslations } from "next-intl";
import type { DrillContext } from "@/lib/claims";
import { drillHref, type Via } from "@/lib/drillSpec";
import type { GridCell } from "@/lib/questionSet";

/**
 * 数字格：一格一道题，点哪格从哪题开始做；停用的题不在这批题里，点了去看那道题。
 * 格子怎么排见 lib/questionSet 的 cellsOfMarks、cellsOfSet。current 是要接着做的那道（在集合里的第几题）。
 */
export function QuestionGrid({ slug, context, via, cells, current }: {
  slug: string; context: DrillContext; via?: Via; cells: readonly GridCell[]; current?: number;
}) {
  const t = useTranslations("practice");
  const say: Record<string, string> = { y: t("lastRight"), x: t("lastWrong"), "-": t("lastNone"), r: t("retired") };
  return (
    <ol className="question-grid num">
      {cells.map(({ n, mark, at, id }) => (
        // ⛔ 不预取：一屏一百格
        <li key={`${n}-${at ?? id}`}>
          <Link href={at == null ? `/questions/${id}` : drillHref(slug, context, { i: at, via })} prefetch={false} data-mark={mark} data-here={(at != null && at === current) || undefined}
                aria-label={t(at != null && at === current ? "gridCellHere" : "gridCell", { n, state: say[mark] })}>{n}</Link>
        </li>
      ))}
    </ol>
  );
}
