import { getLocale, getTranslations } from "next-intl/server";
import { GroupRow } from "@/components/practice/GroupRow";
import { PracticePage } from "@/components/practice/PracticePage";
import { CellLegend } from "@/components/practice/QuestionCells";
import { getBank, listQuestionStatuses } from "@/lib/api";
import { orNotFound } from "@/lib/bankPage";
import { sessionLabel } from "@/lib/drillLabel";
import { listParams } from "@/lib/drillSpec";
import { groupSize, studyGroups } from "@/lib/studyGroups";

export const revalidate = 0;

/** 历年 / 分组：怎么分见 lib/studyGroups。一组一行，一题一格。 */
export default async function YearPage({ params }: { params: Promise<{ slug: string }> }) {
  const { slug } = await params;
  const [t, locale, bank] = await Promise.all([getTranslations("practice"), getLocale(), orNotFound(getBank(slug))]);
  const groups = studyGroups(bank);
  const sets = await Promise.all(groups.map((g) => listQuestionStatuses(slug, listParams(g.ctx))));
  const bySession = groups.some((g) => g.ctx.session);

  return (
    <PracticePage bank={bank} way="year" sub={bySession ? t("yearSubSession") : t("yearSub", { size: groupSize(bank) })}>
      <CellLegend />
      <ol className="group-rows">
        {groups.map(({ ctx }, i) => (
          <GroupRow key={i} slug={slug} context={ctx} set={sets[i]}
                    title={ctx.session ? sessionLabel(bank.meta, ctx.session, locale) : t("group", { n: i + 1 })}
                    range={ctx.session ? t("questions", { n: sets[i].total }) : t("groupRange", { from: ctx.noFrom ?? 1, to: ctx.noTo ?? 1 })} />
        ))}
      </ol>
    </PracticePage>
  );
}
