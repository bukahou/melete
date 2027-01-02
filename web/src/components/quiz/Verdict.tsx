import { useTranslations } from "next-intl";
import type { Reference } from "@/lib/claims";

/**
 * 题目上面那一行：揭晓前写单选还是多选，揭晓后用大字写对错。
 *
 * 整行是 role="status"：揭晓时字变了，读屏会念出来。⛔ 不能等揭晓才插进这一行 —— 新插进来的有的读屏不念。
 */
export function Verdict({ revealed, pickCount, chosen, reference, disputed }: {
  revealed: boolean; pickCount: number; chosen: string; reference: Reference | null;
  /** 各方说法不一样：要说清对错按谁的算 */
  disputed: boolean;
}) {
  const t = useTranslations("quiz");
  const list = (a: string) => [...a].join(t("answerJoin"));
  if (!revealed) {
    return <p role="status" className={`verdict ${pickCount > 1 ? "multi" : ""}`}>{pickCount > 1 ? t("multi", { n: pickCount }) : t("single")}</p>;
  }
  if (!reference) {
    return (
      <div role="status">
        <p className="verdict unknown">{t("noReference")}<span>{t("youPicked", { answer: list(chosen) })}</span></p>
        <p className="note mb-5">{t("noReferenceHint")}</p>
      </div>
    );
  }
  const correct = chosen === reference.answer;
  const basis = disputed ? `${t("comma")}${t("basis", { source: t(`source_${reference.source}`) })}` : "";
  return (
    <p role="status" className={`verdict ${correct ? "right" : "wrong"}`}>
      {correct ? t("right") : t("wrong", { answer: list(reference.answer) })}
      <span>{correct ? t("answerIs", { answer: list(reference.answer) }) : t("youPicked", { answer: list(chosen) })}{basis}</span>
    </p>
  );
}
