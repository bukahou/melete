import { useLocale, useTranslations } from "next-intl";
import type { RetiredNotice } from "@/lib/claims";
import { longDate } from "@/lib/format";

/** 停用走到哪一步、从哪天起。到没到日子由接口算好（stage），⛔ 这里不比日期。 */
export function StageDate({ item }: { item: Pick<RetiredNotice, "stage" | "closedOn" | "endedOn"> }) {
  const t = useTranslations("retired");
  const locale = useLocale();
  const date = item.stage === "closed" ? item.closedOn : item.endedOn;
  return (
    <span className="retired-stage">
      <b className="retired-tag">{t(`stage_${item.stage}`)}</b>
      <small className="num">{date ? t(`since_${item.stage}`, { date: longDate(date, locale) }) : t("since_endedNoDate")}</small>
    </span>
  );
}
