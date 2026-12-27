import type { getTranslations } from "next-intl/server";
import type { Progress } from "@/lib/claims";
import { Figure, FigurePair } from "./home/HomeParts";
import { PassEstimate, type HomeT } from "./home/PassEstimate";
import { Section } from "./Page";

/**
 * 学习履历最上面的「全体」：与首页同一个数、同一条横条（同一个部件），⛔ 不在这里另算一个百分比。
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
          <FigurePair>
            <Figure label={t("answered")} value={progress.seenCount} unit={`/ ${progress.questionCount}`} />
            <Figure label={home("historyTotal")} value={progress.attemptCount} />
          </FigurePair>
          <PassEstimate t={home} estimate={progress.estimate} passGrade={progress.passGrade} examQuestions={examQuestions} />
        </div>
        <p className="mt-4 text-[0.72rem] leading-relaxed text-muted">{t("masteryNote")}</p>
      </div>
    </Section>
  );
}
