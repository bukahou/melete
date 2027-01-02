import type { Progress } from "@/lib/claims";
import { ExamRuler } from "./ExamRuler";
import { gapSentence, type HomeT } from "./text";

/** 现在去考能对多少、离线还差多少。没有预计时只说还要做几题。 */
export function ScorePanel({ t, estimate, passGrade }: {
  t: HomeT;
  estimate: Progress["estimate"];
  /** 没有 = 题库没有官方合格线：照样给预计，不说过不过 */
  passGrade: Progress["passGrade"];
}) {
  const { rate } = estimate;
  return (
    <section className="panel score-panel">
      <h2>{t("scoreTitle")}</h2>
      <div className="score">
        {rate != null && <b className="display num">{rate}<small>%</small></b>}
        <p><strong>{gapSentence(t, estimate, passGrade)}</strong>{rate != null && t("scoreHow")}</p>
      </div>
      <ExamRuler t={t} rate={rate} line={passGrade && { pass: passGrade.passRate, safety: passGrade.safetyRate }} />
    </section>
  );
}
