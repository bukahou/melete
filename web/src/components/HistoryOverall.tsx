import type { getTranslations } from "next-intl/server";
import type { Progress } from "@/lib/claims";
import { PassEstimate, type HomeT } from "./PassEstimate";
import { Section } from "./Page";

/**
 * 学习履历最上面的「全体」：与首页同一个预计，⛔ 不在这里另算一个百分比。
 *
 * 往下各行仍是掌握率 —— 那是用来比较「哪一块弱」的，和「现在去考能对多少」是两种算法，所以在这里说明一句。
 */
export function HistoryOverall({ t, home, progress, examQuestions }: {
  t: Awaited<ReturnType<typeof getTranslations<"history">>>;
  /** 首页的文案：两处说的是同一件事，用同一份 */
  home: HomeT;
  progress: Progress;
  examQuestions?: number;
}) {
  return (
    <Section title={t("overall")}>
      <div className="@container px-4 pt-4">
        {/* 与首页同一个断点：内容区够宽时并排，否则上下堆叠 */}
        <div className="grid gap-x-10 gap-y-5 @min-[700px]:grid-cols-2">
          <div className="my-auto grid grid-cols-2 gap-4">
            <Figure label={t("answered")} value={progress.seenCount} unit={`/ ${progress.questionCount}`} />
            <Figure label={home("historyTotal")} value={progress.attemptCount} />
          </div>
          <PassEstimate t={home} estimate={progress.estimate} passGrade={progress.passGrade} examQuestions={examQuestions} />
        </div>
        <p className="mt-4 text-[0.72rem] leading-relaxed text-muted">{t("masteryNote")}</p>
      </div>
    </Section>
  );
}

/** 一个统计数：小标签在上，数字 + 小单位。⛔ 不放正确率 —— 总体的百分比只留预计那一个。 */
function Figure({ label, value, unit }: { label: string; value: number; unit?: string }) {
  return (
    <div className="text-center">
      <div className="text-[0.78rem] text-muted">{label}</div>
      <div className="num mt-1 text-[1.9rem] font-semibold leading-tight">
        {value}
        {unit && <small className="ml-1 text-[0.8rem] font-normal text-muted">{unit}</small>}
      </div>
    </div>
  );
}
