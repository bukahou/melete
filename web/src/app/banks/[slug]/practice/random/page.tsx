import Link from "next/link";
import { Play } from "lucide-react";
import { getTranslations } from "next-intl/server";
import { PracticePage } from "@/components/practice/PracticePage";
import { RandomRounds } from "@/components/practice/RandomRounds";
import { getBank, getMyPracticePool, getMyRandomRounds } from "@/lib/api";
import { orNotFound } from "@/lib/bankPage";
import { randomStartHref } from "@/lib/drillSpec";

export const revalidate = 0;

/** 随机：抽 10 题、20 题，或者一场考试那么多（不够抽的不列）；下面是最近几轮。 */
export default async function RandomPage({ params }: { params: Promise<{ slug: string }> }) {
  const { slug } = await params;
  const [t, bank, rounds, pool] = await Promise.all([getTranslations("practice"), orNotFound(getBank(slug)), orNotFound(getMyRandomRounds(slug)), orNotFound(getMyPracticePool(slug))]);
  const exam = bank.meta.examQuestions;
  const options = [
    { n: 10, hint: exam === 10 ? t("randomExam") : t("randomShort") },
    { n: 20, hint: exam === 20 ? t("randomExam") : t("randomMiddle") },
    ...(exam && exam !== 10 && exam !== 20 ? [{ n: exam, hint: t("randomExam") }] : []),
  ].filter((o) => o.n <= (pool.featuredOnly ? pool.featuredCount : pool.questionCount));

  return (
    <PracticePage bank={bank} way="random" pool={pool}>
      <ul className="random-cards">
        {options.map(({ n, hint }) => (
          <li key={n} className="panel">
            <b className="display num">{n}<small>{t("questionUnit")}</small></b>
            <p>{hint}</p>
            {/* ⛔ 不预取：点的那一刻才抽题，预取来的那一批点两次是同一批 */}
            <Link href={randomStartHref(slug, n, pool.featuredOnly)} prefetch={false} className="btn" aria-label={t("randomStart", { n })}>
              <Play size={15} fill="currentColor" strokeWidth={0} aria-hidden />{t("start")}
            </Link>
          </li>
        ))}
      </ul>
      <RandomRounds slug={slug} rounds={rounds} />
    </PracticePage>
  );
}
