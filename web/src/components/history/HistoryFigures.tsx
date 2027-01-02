import { useTranslations } from "next-intl";
import type { Progress } from "@/lib/claims";

/** 带正负号的点数。负号用「−」：连字符太短，和数字挤在一起看不清。 */
const signed = (points: number) => (points > 0 ? `+${points}` : points < 0 ? `−${Math.abs(points)}` : "±0");

/** 四块数：做过几题、现在预计能答对多少（有得比时写比两周前变了多少）、最近几天答了几次、连续几天。都是接口给的。 */
export function HistoryFigures({ progress, weekAttempts, streakDays }: { progress: Progress; weekAttempts: number; streakDays: number }) {
  const t = useTranslations("history");
  const { rate, change } = progress.estimate;
  const figures = [
    { value: t("number", { n: progress.seenCount }), label: t("seen", { n: progress.questionCount }) },
    { value: rate ?? "—", unit: rate != null && "%", label: change ? `${t("expected")}${t("comma")}${t("change", { days: change.days, points: signed(change.points) })}` : t("expected") },
    { value: t("number", { n: weekAttempts }), label: t("week", { n: progress.attemptCount }) },
    { value: t("number", { n: streakDays }), unit: t("dayUnit"), label: t("streak") },
  ];
  return (
    <dl className="figures">
      {figures.map((f) => <div key={f.label} className="panel"><dt>{f.label}</dt><dd className="display num">{f.value}{f.unit && <small>{f.unit}</small>}</dd></div>)}
    </dl>
  );
}
