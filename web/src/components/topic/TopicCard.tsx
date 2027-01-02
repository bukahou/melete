import Link from "next/link";
import { useLocale, useTranslations } from "next-intl";
import { TopicPoster } from "@/components/cover/TopicPoster";
import { nameLang } from "@/components/home/text";
import type { TopicMapTopic } from "@/lib/claims";
import { topicHref } from "@/lib/drillSpec";

/**
 * 一个考点：海报，角上是正确率，下面是做过几题。
 * byStanding：封面按掌握档位（level）由灰暗到全亮；要补还是拿稳另外用字写出来，⛔ 不只靠明暗。
 * ⛔ 不预取：一屏几十张，预取就是几十个请求。
 */
export function TopicCard({ slug, topic, bankLocale, byStanding }: { slug: string; topic: TopicMapTopic; bankLocale: string; byStanding?: boolean }) {
  const t = useTranslations("topic");
  const locale = useLocale();
  const { name, rate, seenCount, questionCount, standing, level } = topic;
  const done = seenCount > 0 ? t("seenOf", { seen: seenCount, count: questionCount }) : t("unseenOf", { count: questionCount });
  const word = byStanding && (standing === "weak" || standing === "steady") ? t(`standing_${standing}`) : undefined;
  return (
    <Link href={topicHref(slug, topic)} prefetch={false} className="topic-card" data-level={byStanding ? level : undefined}>
      <TopicPoster name={name} lang={nameLang(topic.localized, locale, bankLocale)} cover={topic.cover} badge={rate != null && seenCount > 0 ? `${rate}%` : undefined} />
      <small className="num">{word && <b>{word}</b>}<span>{done}</span></small>
    </Link>
  );
}
