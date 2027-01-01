import { useTranslations } from "next-intl";
import type { Progress } from "@/lib/claims";

/** 带正负号的点数。负号用「−」：连字符太短，和数字挤在一起看不清。 */
const signed = (points: number) => (points > 0 ? `+${points}` : points < 0 ? `−${Math.abs(points)}` : "±0");

/** 一排数：做过几题、答了几次、最近几天、连续几天；有得比的时候再加上预计比两周前变了多少。都是接口给的。 */
export function HistoryFigures({ progress, weekAttempts, streakDays }: { progress: Progress; weekAttempts: number; streakDays: number }) {
  const t = useTranslations("history");
  const { change } = progress.estimate;
  const figures = [
    { value: progress.seenCount, label: t("seen", { n: progress.questionCount }) },
    { value: progress.attemptCount, label: t("attempts") },
    { value: weekAttempts, label: t("week") },
    { value: t("days", { n: streakDays }), label: t("streak") },
    ...(change ? [{ value: t("points", { n: signed(change.points) }), label: t("change", { days: change.days }) }] : []),
  ];
  return (
    <dl className="figures">
      {figures.map((f) => <div key={f.label}><dt>{f.label}</dt><dd className="num">{f.value}</dd></div>)}
    </dl>
  );
}
