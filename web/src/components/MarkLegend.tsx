import { useTranslations } from "next-intl";

/** 一点一道题的三种点：实心 = 上次对，空心 = 上次错，小灰点 = 没做过。 */
export function MarkLegend({ current, inHead }: { /** 数字格里还有「做到这里」 */ current?: boolean; /** 放在一节标题的右边 */ inHead?: boolean }) {
  const t = useTranslations("practice");
  return (
    <p className={`mark-legend ${inHead ? "section-side" : ""}`}>
      <span><i className="right" />{t("lastRight")}</span><span><i className="wrong" />{t("lastWrong")}</span><span><i />{t("lastNone")}</span>
      {current && <span><i className="here" />{t("legendHere")}</span>}
    </p>
  );
}
