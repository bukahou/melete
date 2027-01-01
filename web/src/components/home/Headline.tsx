import type { getTranslations } from "next-intl/server";
import type { Progress } from "@/lib/claims";
import { ExamRuler } from "./ExamRuler";

/** 首页各部件共用的文案函数（messages 的 home 一节）。 */
export type HomeT = Awaited<ReturnType<typeof getTranslations<"home">>>;

/**
 * 首页最上面一句话：现在去考预计能对多少，离线还差多少；右边放唯一的实底按钮（action），下面是刻度尺。
 *
 * ⛔ 这里不算数、不比大小：预计、还差几点、是哪一档，都是接口给的（ScoreEstimate / PassGrade）。
 */
export function Headline({ t, estimate, passGrade, action }: {
  t: HomeT;
  estimate: Progress["estimate"];
  /** 没有 = 题库没有官方合格线：照样给预计，不说过不过 */
  passGrade: Progress["passGrade"];
  action: React.ReactNode;
}) {
  return (
    <section>
      <div className="home-top">
        <h1>{sentence(t, estimate, passGrade)}</h1>
        {action}
      </div>
      <ExamRuler t={t} rate={estimate.rate}
                 line={passGrade && { pass: passGrade.passRate, safety: passGrade.safetyRate }} />
    </section>
  );
}

function sentence(t: HomeT, { rate, remaining }: Progress["estimate"], passGrade: Progress["passGrade"]) {
  const marks = { b: (c: React.ReactNode) => <b>{c}</b>, br: () => <br /> };
  if (rate == null) return t.rich(passGrade ? "waiting" : "waitingNoLine", { ...marks, n: remaining });
  const expected = { ...marks, rate };
  if (!passGrade?.grade) return t.rich("expectedNoLine", expected);
  return t.rich(`expected_${passGrade.grade}`, { ...expected, points: passGrade.next?.points ?? 0 });
}
