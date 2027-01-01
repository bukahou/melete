import { useTranslations } from "next-intl";
import type { QuestionStatusSet } from "@/lib/claims";

/** 一题一格：上次对、上次错、没做过。第 i 格就是这一组的第 i 题。 */
export function QuestionCells({ set, tall }: { set: QuestionStatusSet; tall?: boolean }) {
  const t = useTranslations("practice");
  const { total, answered, wrong } = set;
  return (
    <div role="img" aria-label={t("cells", { total, answered, wrong })} className={`cells ${tall ? "cells-tall" : ""}`}>
      {set.items.map((q) => <i key={q.id} className={q.lastCorrect === true ? "right" : q.lastCorrect === false ? "wrong" : undefined} />)}
    </div>
  );
}

/** 三种颜色的意思。 */
export function CellLegend() {
  const t = useTranslations("practice");
  return (
    <p className="cell-legend">
      <i className="right" />{t("legendRight")}<i className="wrong" />{t("legendWrong")}<i />{t("legendUnseen")}
    </p>
  );
}
