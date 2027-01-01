import Link from "next/link";
import type { Activity } from "@/lib/claims";
import { dayLabel } from "@/lib/format";
import type { HomeT } from "./Headline";

/**
 * 最近一段时间每天答了多少。数的是作答次数，重做也算，所以文案写「次」，⛔ 不写「题」。
 *
 * lately 是其中最近的一小段（最右边几根深色的柱子），合计由接口另给，⛔ 不在这里加。
 */
export function RecentActivity({ t, locale, activity, lately }: { t: HomeT; locale: string; activity: Activity; lately: Activity }) {
  const { buckets, total } = activity;
  const tallest = Math.max(1, ...buckets.map((b) => b.attemptCount));
  const dark = lately.buckets.length;
  const days = buckets.length;
  return (
    <section>
      <div className="section-head">
        <h2 className="section-title">{total.attemptCount > 0 ? t("recent", { days, n: total.attemptCount }) : t("recentNone", { days })}</h2>
        <Link className="text-link" href="/history">{t("toHistory")}</Link>
      </div>
      <div className="day-bars" role="img" aria-label={t("recentChart", { days, max: Math.max(...buckets.map((b) => b.attemptCount)) })}>
        {buckets.map((b, i) => (
          <i key={b.date} title={t("recentDay", { day: dayLabel(b.date, locale), n: b.attemptCount })}
             className={b.attemptCount === 0 ? "none" : i >= days - dark ? "lately" : ""}
             style={{ height: `${(b.attemptCount / tallest) * 100}%` }} />
        ))}
      </div>
      <div className="mt-1.5 flex justify-between text-[13px] text-muted">
        <span>{buckets[0] && dayLabel(buckets[0].date, locale)}</span>
        <b className="font-semibold text-ink">{total.attemptCount > 0 ? t("recentLately", { days: dark, n: lately.total.attemptCount }) : t("today")}</b>
      </div>
    </section>
  );
}
