import type { Activity } from "@/lib/claims";
import { dayLabel } from "@/lib/format";
import type { HomeT } from "./text";

/** 最近一段时间每天答了多少，最右边是今天。数的是作答次数，重做也算，所以文案写「次」，⛔ 不写「题」。 */
export function RecentPanel({ t, locale, activity, streakDays }: { t: HomeT; locale: string; activity: Activity; streakDays: number }) {
  const { buckets, total } = activity;
  const days = buckets.length;
  const busiest = Math.max(0, ...buckets.map((b) => b.attemptCount));
  const summary = total.attemptCount === 0 ? t("recentNone") : streakDays > 1 ? t("recentStreak", { n: total.attemptCount, days: streakDays }) : t("recentCount", { n: total.attemptCount });
  return (
    <section className="panel">
      <h2 className="flex items-baseline justify-between gap-3">{t("recent", { days })}<small className="num text-[13px] font-medium text-muted">{summary}</small></h2>
      <div className="day-bars" role="img" aria-label={t("recentChart", { days, max: busiest })}>
        {buckets.map((b) => (
          <i key={b.date} title={t("recentDay", { day: dayLabel(b.date, locale), n: b.attemptCount })} className={b.attemptCount === 0 ? "none" : undefined}
             style={{ height: `${(b.attemptCount / Math.max(1, busiest)) * 100}%` }} />
        ))}
      </div>
      <div className="mt-2 flex justify-between text-[12.5px] text-muted"><span>{buckets[0] && dayLabel(buckets[0].date, locale)}</span><span>{t("today")}</span></div>
    </section>
  );
}
