"use client";

import { useRef, useState } from "react";
import { useLocale, useTranslations } from "next-intl";
import { activityChart, type ActivityChartData } from "@/lib/activityChart";
import type { Activity, ActivityBucket } from "@/lib/claims";
import { dayLabel } from "@/lib/format";

/**
 * 两张图、同一条时间轴：每格的作答次数（柱）、正确率（线）。
 *
 * 鼠标停上去、手指点一下、键盘左右键，都能看到那一格的日期与数；读屏另有一张表，内容一样。
 * 次数数的是作答，重做也算，所以写「次」，⛔ 不写「题」。
 */
export function ActivityCharts({ activity, safetyRate }: { activity: Activity; safetyRate?: number }) {
  const t = useTranslations("history");
  const locale = useLocale();
  const chart = activityChart(activity, safetyRate);
  const { bucket: unit, buckets } = activity;
  const when = (b: ActivityBucket) => (b.date === b.endDate ? dayLabel(b.date, locale) : t("span", { from: dayLabel(b.date, locale), to: dayLabel(b.endDate, locale) }));
  const detail = (b: ActivityBucket) => (b.rate == null ? t("noneThen") : `${t("times", { n: b.attemptCount })} · ${t("rateOf", { n: b.rate })}`);
  const plot = { buckets, when, detail };
  const ends = <p className="chart-ends num"><span>{dayLabel(buckets[0].date, locale)}</span><span>{t("today")}</span></p>;
  return (
    <div className="charts">
      <section className="panel">
        <h2><span id="chart-count">{t(`count_${unit}`)}</span><small className="num">{t(`most_${unit}`, { n: chart.most })}</small></h2>
        <Plot {...plot} labelledBy="chart-count">
          <Bars chart={chart} />
        </Plot>
        {ends}
      </section>
      <section className="panel">
        <h2><span id="chart-rate">{t(`rate_${unit}`)}</span></h2>
        <Plot {...plot} labelledBy="chart-rate"
              side={<>
                {chart.safetyY != null && <span style={{ top: `${chart.safetyY}%` }}>{t("safety", { n: safetyRate ?? 0 })}</span>}
                <span style={{ top: "100%" }}>{chart.floor}%</span>
              </>}>
          <RateLine chart={chart} />
        </Plot>
        {ends}
      </section>

      <table className="sr-only">
        <caption>{t(`count_${unit}`)}</caption>
        <thead><tr><th>{t("colDate")}</th><th>{t("colCount")}</th><th>{t("colRate")}</th></tr></thead>
        <tbody>
          {buckets.filter((b) => b.attemptCount > 0).map((b) => (
            <tr key={b.date}><th>{when(b)}</th><td>{b.attemptCount}</td><td>{b.rate}%</td></tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

/** 画图的那一块：管「现在看的是哪一格」。给键盘当一根能左右拨的滑杆用，念出来的是那一格的日期与数。 */
function Plot({ buckets, when, detail, labelledBy, side, children }: {
  buckets: ActivityBucket[]; when: (b: ActivityBucket) => string; detail: (b: ActivityBucket) => string;
  labelledBy: string; /** 右边的刻度 */ side?: React.ReactNode; children: React.ReactNode;
}) {
  const t = useTranslations("history");
  const box = useRef<HTMLDivElement>(null);
  const [at, setAt] = useState<number>();
  const last = buckets.length - 1;
  const clamp = (i: number) => Math.min(last, Math.max(0, i));
  const pointTo = (x: number) => {
    const r = box.current!.getBoundingClientRect();
    setAt(clamp(Math.floor(((x - r.left) / r.width) * buckets.length)));
  };
  const onKey = (e: React.KeyboardEvent) => {
    const now = at ?? last;
    const next = { ArrowLeft: now - 1, ArrowRight: now + 1, Home: 0, End: last }[e.key];
    if (next == null) return;
    e.preventDefault();
    setAt(clamp(next));
  };
  const center = at == null ? 0 : ((at + 0.5) / buckets.length) * 100;
  const shown = buckets[at ?? last];

  return (
    <div className={side ? "chart with-side" : "chart"}>
      <div ref={box} className="chart-plot" role="slider" tabIndex={0} aria-labelledby={labelledBy} aria-describedby={`${labelledBy}-hint`}
           aria-valuemin={0} aria-valuemax={last} aria-valuenow={at ?? last} aria-valuetext={`${when(shown)}${t("comma")}${detail(shown)}`}
           onPointerMove={(e) => { if (e.pointerType === "mouse") pointTo(e.clientX); }} onPointerDown={(e) => pointTo(e.clientX)}
           onPointerLeave={(e) => { if (e.pointerType === "mouse") setAt(undefined); }}
           onFocus={(e) => { if (e.target.matches(":focus-visible")) setAt((now) => now ?? last); }} onBlur={() => setAt(undefined)} onKeyDown={onKey}>
        {children}
        {at != null && (
          <>
            <i className="chart-cursor" style={{ left: `${center}%` }} />
            {/* 靠边的时候往里让，⛔ 不伸出屏幕 */}
            <span className="chart-tip" aria-hidden style={{ left: `${center}%`, transform: `translateX(-${center}%)` }}><b>{when(shown)}</b>{detail(shown)}</span>
          </>
        )}
      </div>
      {side && <div className="chart-side num" aria-hidden>{side}</div>}
      <span id={`${labelledBy}-hint`} className="sr-only">{t("chartHint")}</span>
    </div>
  );
}

function Bars({ chart }: { chart: ActivityChartData }) {
  return (
    <div className="chart-bars" aria-hidden>
      {chart.points.map((p) => <i key={p.bucket.date} className={p.bucket.attemptCount === 0 ? "none" : ""} style={{ height: `${p.height}%` }} />)}
    </div>
  );
}

function RateLine({ chart: { points, runs, safetyY } }: { chart: ActivityChartData }) {
  const x = (i: number) => ((i + 0.5) / points.length) * 100;
  return (
    <div className="chart-rate" aria-hidden>
      <svg viewBox="0 0 100 100" preserveAspectRatio="none">
        {safetyY != null && <line className="safety" x1="0" x2="100" y1={safetyY} y2={safetyY} />}
        {runs.filter((r) => r.ys.length > 1).map(({ from, ys }) => {
          const line = ys.map((y, k) => `${x(from + k)},${y}`).join(" ");
          return <g key={from}><polygon points={`${x(from)},100 ${line} ${x(from + ys.length - 1)},100`} /><polyline points={line} /></g>;
        })}
      </svg>
      {/* 点不放进 svg：它横向拉伸过，圆会变扁 */}
      {points.map((p, i) => p.y != null && <i key={p.bucket.date} className={points.length > 45 ? "small" : ""} style={{ left: `${x(i)}%`, top: `${p.y}%` }} />)}
    </div>
  );
}
