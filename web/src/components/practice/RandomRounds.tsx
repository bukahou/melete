import Link from "next/link";
import { useTranslations } from "next-intl";
import type { RandomRound } from "@/lib/claims";
import { drillHref } from "@/lib/drillSpec";
import { LocalTime } from "../LocalTime";

/** 最近几轮随机：什么时候、几题对几题。点了看那一轮的小结。一轮都没有就不显示。 */
export function RandomRounds({ slug, rounds }: { slug: string; rounds: RandomRound[] }) {
  const t = useTranslations("practice");
  if (rounds.length === 0) return null;
  return (
    <section className="home-section">
      <div className="section-head"><h2>{t("rounds")}</h2></div>
      <div className="score-rows">
        {rounds.map(({ context, lastAt, total, answered, correct, rate }) => (
          // 走过最后一题就是小结：位置 = 这一轮的题数
          <Link key={`${context.seed}-${context.featuredOnly ?? false}`} href={drillHref(slug, context, { i: total })} prefetch={false}>
            <strong><LocalTime iso={lastAt} />{context.featuredOnly && <small>{t("featuredRound")}</small>}</strong>
            <span>{t(answered < total ? "roundPartial" : "roundScore", { total, answered, correct })}</span>
            <span className="bar bar-progress"><span style={{ width: `${rate}%` }} /></span>
            <b>{rate}%</b>
          </Link>
        ))}
      </div>
    </section>
  );
}
