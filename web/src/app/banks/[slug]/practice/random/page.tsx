import Link from "next/link";
import { getTranslations } from "next-intl/server";
import { PracticePage } from "@/components/practice/PracticePage";
import { RandomRounds } from "@/components/practice/RandomRounds";
import { getBank, getMyRandomRounds } from "@/lib/api";
import { orNotFound } from "@/lib/bankPage";

export const revalidate = 0;

/** 随机：抽 10 题、20 题，或者一场考试那么多；下面是最近几轮。 */
export default async function RandomPage({ params }: { params: Promise<{ slug: string }> }) {
  const { slug } = await params;
  const [t, bank, rounds] = await Promise.all([getTranslations("practice"), orNotFound(getBank(slug)), orNotFound(getMyRandomRounds(slug))]);
  const exam = bank.meta.examQuestions;
  const options = [
    { n: 10, hint: exam === 10 ? t("randomExam") : t("randomShort") },
    { n: 20, hint: exam === 20 ? t("randomExam") : t("randomMiddle") },
    ...(exam && exam !== 10 && exam !== 20 ? [{ n: exam, hint: t("randomExam") }] : []),
  ].filter((o) => o.n <= bank.stats.questionCount);

  return (
    <PracticePage bank={bank} way="random" sub={t("randomSub")}>
      <div className="random-cards">
        {options.map(({ n, hint }) => (
          // ⛔ 不预取：点的那一刻才抽题，预取来的那一批点两次是同一批
          <Link key={n} href={`/banks/${slug}/practice/random/start?n=${n}`} prefetch={false}>
            <b>{t.rich("randomCount", { n, small: (c) => <small>{c}</small> })}</b>
            <span>{hint}</span>
            <i aria-hidden className="pips">{Array.from({ length: n }, (_, i) => <i key={i} />)}</i>
          </Link>
        ))}
      </div>
      <RandomRounds slug={slug} rounds={rounds} />
    </PracticePage>
  );
}
