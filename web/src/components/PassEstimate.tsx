import type { getTranslations } from "next-intl/server";
import type { Grade, Progress } from "@/lib/claims";

/** 文案函数（messages 的 dash 一节）。 */
export type HomeT = Awaited<ReturnType<typeof getTranslations<"dash">>>;

/** 状态词的颜色：过了合格线的两档用 ok，差得不多用 caution，差得远用 warn。 */
const GRADE_TONE: Record<Grade, string> = {
  A: "text-ok",
  B: "text-ok",
  C: "text-caution",
  D: "text-warn",
};

/** 带正负号的点数。负号用「−」：连字符太短，和数字挤在一起看不清。 */
const signed = (points: number) =>
  points > 0 ? `+${points}` : points < 0 ? `−${Math.abs(points)}` : "±0";

/**
 * 合格判定的内容：现在去考预计能对多少，离合格线还有多远。学习履历页顶部用。
 *
 * ⛔ 这里不算任何数：预计正确率、两条线、还差几个点、与多少天前比，全部由后端给（契约 ScoreEstimate / PassGrade）。
 * 等级只翻译成状态词，⛔ 不显示 A–D 字母。
 */
export function PassEstimate({ t, estimate, passGrade, examQuestions }: {
  t: HomeT;
  estimate: Progress["estimate"];
  /** 缺省 = 题库没有官方合格线：照样给数，不判断过不过 */
  passGrade: Progress["passGrade"];
  /** 一场正式考试的题数（题库元数据）；没写就不解释门槛是多少 */
  examQuestions?: number;
}) {
  const { rate, change } = estimate;
  const waiting = rate == null;
  const label = waiting
    ? t("estimateWaiting", { n: estimate.remaining })
    : t(passGrade ? "estimateLabel" : "estimateLabelNoLine");
  const next = passGrade?.next;
  const gap = waiting ? null : next ? t(`passNext_${next.line}`, { n: next.points }) : t("passNextNone");

  return (
    <div className="text-[0.78rem] text-muted">
      <p className="leading-normal">{label}</p>
      <div className="flex flex-wrap items-baseline gap-x-3">
        {waiting ? (
          <span className="text-[2.5rem] font-semibold leading-tight">—</span>
        ) : (
          <span className="text-[2.5rem] font-semibold leading-tight tracking-tight text-ink tabular-nums">
            <small className="mr-0.5 text-[1.06rem] font-medium tracking-normal text-muted">{t("estimateApprox")}</small>
            {rate}
            <small className="ml-0.5 text-[1.06rem] font-medium tracking-normal text-muted">%</small>
          </span>
        )}
        {passGrade?.grade && (
          <span className={`text-[0.94rem] font-semibold ${GRADE_TONE[passGrade.grade]}`}>{t(`passWord_${passGrade.grade}`)}</span>
        )}
        {passGrade && change && (
          <span className="ml-auto whitespace-nowrap tabular-nums">
            {t("estimateChange", { days: change.days, points: signed(change.points) })}
          </span>
        )}
      </div>
      {passGrade ? (
        <PassRuler t={t} rate={rate} pass={passGrade.passRate} safety={passGrade.safetyRate} note={gap} />
      ) : (
        <p className="mt-3 leading-relaxed">{t("passNone")}</p>
      )}
      {waiting && passGrade && examQuestions != null && (
        <p className="mt-0.5 leading-relaxed">{t("estimateWaitingNote", { n: examQuestions })}</p>
      )}
    </div>
  );
}

/**
 * 横条：空槽 + 绿色区（合格线往右）+ 现在的位置。
 *
 * 下面一行是两条线的名字和「还差几个点」。线的名字贴着自己的刻度；地方不够时
 * （窄屏、日文）「还差几个点」自动换到下一行，安全线的名字往左让，⛔ 不会互相压住。
 */
function PassRuler({ t, rate, pass, safety, note }: {
  t: HomeT; rate: number | undefined; pass: number; safety: number; note: string | null;
}) {
  return (
    <div className="mt-2.5">
      <div className="pass-bar" role="img"
           aria-label={rate == null ? t("rulerLabelWaiting", { pass, safety }) : t("rulerLabel", { rate, pass, safety })}>
        <div className="pass-bar-track">
          <span className="pass-bar-pass" style={{ left: `${pass}%`, right: 0 }} />
          <span className="pass-bar-safety" style={{ left: `${safety}%`, right: 0 }} />
          {rate != null && <span className="pass-bar-fill" style={{ width: `${rate}%` }} />}
        </div>
        <span className="pass-bar-tick" style={{ left: `${pass}%` }} />
        <span className="pass-bar-tick" style={{ left: `${safety}%` }} />
        {rate != null && <span className="pass-bar-mark" style={{ left: `${rate}%` }} />}
      </div>
      <div className="grid text-[0.75rem] leading-normal tabular-nums [&>*]:col-start-1 [&>*]:row-start-1">
        {/* 从 0 到合格线这一段：右端是线名，左端是「还差几个点」 */}
        <div className="flex flex-row-reverse flex-wrap gap-x-2" style={{ width: `${pass}%` }}>
          <span className="whitespace-nowrap" aria-hidden>{t("rulerPass", { rate: pass })}</span>
          {note && <span className="flex-1 whitespace-nowrap">{note}</span>}
        </div>
        {/* 从 0 到安全线的占位可以被压缩：线名放不下时整体左移，⛔ 不伸出卡片 */}
        <div className="flex" aria-hidden>
          <span style={{ flex: `0 1 ${safety}%` }} />
          <span className="shrink-0 whitespace-nowrap">{t("rulerSafety", { rate: safety })}</span>
        </div>
      </div>
    </div>
  );
}
