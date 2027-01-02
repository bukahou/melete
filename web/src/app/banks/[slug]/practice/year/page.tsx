import { getLocale, getTranslations } from "next-intl/server";
import { MarkLegend } from "@/components/MarkLegend";
import { PracticePage } from "@/components/practice/PracticePage";
import { SetTile } from "@/components/practice/SetTile";
import { getBank, listQuestionStatuses } from "@/lib/api";
import { orNotFound } from "@/lib/bankPage";
import { sessionLabel } from "@/lib/drillLabel";
import { listParams } from "@/lib/drillSpec";
import { studyGroups } from "@/lib/studyGroups";

export const revalidate = 0;

/** 历年 / 分组：怎么分见 lib/studyGroups。一组一张卡，一个点一道题。 */
export default async function YearPage({ params }: { params: Promise<{ slug: string }> }) {
  const { slug } = await params;
  const [t, locale, bank] = await Promise.all([getTranslations("practice"), getLocale(), orNotFound(getBank(slug))]);
  const groups = studyGroups(bank);
  const sets = await Promise.all(groups.map((g) => listQuestionStatuses(slug, listParams(g.ctx), { withRetired: true })));
  return (
    <PracticePage bank={bank} way="year">
      <MarkLegend retired={sets.some((s) => s.items.some((q) => q.retired))} />
      <ol className="set-tiles">
        {groups.map(({ ctx }, i) => (
          <SetTile key={i} slug={slug} context={ctx} set={sets[i]} named={Boolean(ctx.session)}
                   title={ctx.session ? sessionLabel(bank.meta, ctx.session, locale) : String(i + 1)}
                   range={t("groupRange", { from: ctx.noFrom ?? 1, to: ctx.noTo ?? sets[i].total })} />
        ))}
      </ol>
    </PracticePage>
  );
}
