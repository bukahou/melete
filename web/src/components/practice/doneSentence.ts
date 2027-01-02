import type { getTranslations } from "next-intl/server";
import type { SetSummary } from "@/lib/claims";

/** 练题各页的文案函数（messages 的 practice 一节）。 */
export type PracticeT = Awaited<ReturnType<typeof getTranslations<"practice">>>;

/** 一批题做得怎样的那一句：还没开始、做过几题还错着几题、都对了。数都是接口给的。 */
export function doneSentence(t: PracticeT, { total, answered, wrong }: Pick<SetSummary, "total" | "answered" | "wrong">): string {
  if (answered === 0) return t("doneNone");
  return t(wrong > 0 ? "doneWrong" : "doneAllRight", { total, answered, wrong });
}
