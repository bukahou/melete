import { useTranslations } from "next-intl";
import type { Round } from "@/lib/round";

/** 编号写得下的格子最多这么多个；再多就一题一个点。 */
const NUMBERED = 20;

/**
 * 「这一轮」做到哪了。label 是这一轮的名字（第 1–100 题、错题 · 某考点 …）。
 *
 * 20 题以内一题一个编号方格，100 题以内一题一个点，再多只写数。
 * 会缩短的集合没有 round：只说这一轮做了几题、还剩几题。
 */
export function RoundPanel({ label, round, index, done, left }: {
  label: string; round?: Round; index: number; done: number; left: number;
}) {
  const t = useTranslations("quiz");
  const { cells, ...counts } = round ?? {};
  return (
    <section className="panel">
      <h2>{t("round")}</h2>
      <p className="cap">
        {label}{t("comma")}
        {round ? t(cells ? "roundAnswered" : "roundAnsweredShort", counts) : t("roundShrinking", { done, left })}
      </p>
      {cells && <RoundCells cells={cells} now={index} label={t("roundCells", { now: index + 1, ...counts })} />}
    </section>
  );
}

/** 一题一格：实心 = 上次对，空心 = 上次错，其余没做过（与首页的知识地图同一套画法）；now 是正在做的那一题。 */
export function RoundCells({ cells, now, label }: { cells: NonNullable<Round["cells"]>; now?: number; label: string }) {
  const numbered = cells.length <= NUMBERED;
  return (
    <div role="img" aria-label={label} className={numbered ? "round" : "round round-dots"}
         style={{ "--per-row": numbered ? Math.min(cells.length, 10) : 20 } as React.CSSProperties}>
      {cells.map((last, i) => (
        <i key={i} className={`${last === true ? "right" : last === false ? "wrong" : ""} ${i === now ? "now" : ""}`}>{numbered && i + 1}</i>
      ))}
    </div>
  );
}
