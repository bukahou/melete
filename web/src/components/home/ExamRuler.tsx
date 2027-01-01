import type { HomeT } from "./Headline";

/**
 * 刻度尺：0 到 100，合格线往右一段、安全线往右更深一段，针指着预计能对多少。
 * 没有预计时没有针；题库没有合格线时没有线。位置就是接口给的百分比。
 */
export function ExamRuler({ t, rate, line }: {
  t: HomeT;
  rate?: number;
  line?: { pass: number; safety: number };
}) {
  const label = line
    ? t(rate == null ? "rulerWaiting" : "ruler", { rate: rate ?? 0, ...line })
    : t(rate == null ? "rulerBare" : "rulerNoLine", { rate: rate ?? 0 });
  return (
    <div className="exam-ruler" role="img" aria-label={label}>
      <div className="exam-ruler-ticks" />
      <div className="exam-ruler-line" />
      {line && (
        <>
          <div className="exam-ruler-zone" style={{ left: `${line.pass}%`, background: "var(--color-level-3)" }} />
          <div className="exam-ruler-zone" style={{ left: `${line.safety}%`, background: "var(--color-level-5)" }} />
        </>
      )}
      {rate != null && (
        <svg className="exam-ruler-pin" style={{ left: `${rate}%` }} viewBox="0 0 13 34" aria-hidden>
          <path d="M6.5 34L4.6 15 1 10.5 6.5 0 12 10.5 8.4 15z" />
        </svg>
      )}
      <span className="exam-ruler-label num" style={{ left: 0 }}>0</span>
      {line && (
        <>
          {/* 两条线常常只隔几个百分点：合格写在线的左边、安全写在线的右边，窄屏上也不会叠在一起 */}
          <span className="exam-ruler-label" style={{ right: `${100 - line.pass}%` }}>{t("rulerPass")}<b>{line.pass}</b></span>
          {/* 前面的空当可以被压缩：安全线很靠右时整个往左让，⛔ 不伸出去 */}
          <span className="exam-ruler-label flex w-full">
            <span style={{ flex: `0 1 ${line.safety}%` }} />
            <span className="shrink-0">{t("rulerSafety")}<b>{line.safety}</b></span>
          </span>
        </>
      )}
      <span className="exam-ruler-label exam-ruler-end num" style={{ right: 0 }}>100</span>
    </div>
  );
}
