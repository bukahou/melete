import type { getTranslations } from "next-intl/server";
import type { Progress } from "@/lib/claims";

/** 首页各部件共用的文案函数（messages 的 home 一节）。 */
export type HomeT = Awaited<ReturnType<typeof getTranslations<"home">>>;

/**
 * 离线还差多少那一句；没有预计时是还要做几题。学习履历用的是同一句。
 * ⛔ 这里不算数、不比大小：还差几点、是哪一档，都是接口给的（ScoreEstimate / PassGrade）。
 */
export function gapSentence(t: HomeT, { rate, remaining }: Progress["estimate"], passGrade: Progress["passGrade"]): string {
  if (rate == null) return t(passGrade ? "waiting" : "waitingNoLine", { n: remaining });
  if (!passGrade?.grade) return t("gapNoLine");
  return t(`gap_${passGrade.grade}`, { points: passGrade.next?.points ?? 0 });
}

/** 名字是哪种语言的：接口说给的就是界面语言，否则是题库自己的。 */
export const nameLang = (localized: boolean, locale: string, bankLocale: string) => (localized ? locale : bankLocale);
