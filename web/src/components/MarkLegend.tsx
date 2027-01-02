import { useTranslations } from "next-intl";

/** 一点一道题的几种点：实心 = 上次对，空心 = 上次错，小灰点 = 没做过；短线 = 停用的题，不计数。 */
export function MarkLegend({ current, retired, inHead }: { /** 数字格里还有「做到这里」 */ current?: boolean; /** 里面有停用的题 */ retired?: boolean; /** 放在一节标题的右边 */ inHead?: boolean }) {
  const t = useTranslations("practice");
  return (
    <p className={`mark-legend ${inHead ? "section-side" : ""}`}>
      <span><i className="right" />{t("lastRight")}</span><span><i className="wrong" />{t("lastWrong")}</span><span><i />{t("lastNone")}</span>
      {retired && <span><i className="retired" />{t("retired")}</span>}
      {current && <span><i className="here" />{t("legendHere")}</span>}
    </p>
  );
}
