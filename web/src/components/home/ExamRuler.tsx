import type { HomeT } from "./text";

/**
 * 一条 0 到 100 的横条：填到预计能对多少，合格线、安全线各一道刻度。
 * 没有预计时是空的；题库没有合格线时没有刻度。位置就是接口给的百分比。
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
      <div className="bar bar-progress">{rate != null && <span style={{ width: `${rate}%` }} />}</div>
      {line && (
        <>
          <i style={{ left: `${line.pass}%` }} />
          <i style={{ left: `${line.safety}%` }} />
          {/* 两条线常常只隔几个百分点：合格写在线的左边、安全写在线的右边，窄屏上也不会叠在一起 */}
          <span style={{ right: `${100 - line.pass}%` }}>{t("rulerPass")} {line.pass}</span>
          {/* 前面的空当可以被压缩：安全线很靠右时整个往左让，⛔ 不伸出去 */}
          <span className="flex w-full">
            <span style={{ flex: `0 1 ${line.safety}%` }} />
            <span className="shrink-0">{t("rulerSafety")} {line.safety}</span>
          </span>
        </>
      )}
    </div>
  );
}
