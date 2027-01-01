import { useTranslations } from "next-intl";
import type { QuestionTerm } from "@/lib/claims";

/** 一个考点标签和去练它的地址。 */
export type TopicLink = { id: number; name: string; href: string };

/**
 * 这题考的：术语（去查）与考点（去练）。
 * 都开新的标签页：查完回来这道题还在原来的样子；在同一页里走开，答过的状态就没了，再答会多记一条。
 */
export function QuestionTopics({ slug, terms, topics }: { slug: string; terms: QuestionTerm[]; topics: TopicLink[] }) {
  const t = useTranslations("quiz");
  if (terms.length === 0 && topics.length === 0) return null;
  const newTab = { target: "_blank", rel: "noopener" };
  return (
    <section>
      <h2 className="section-title">{t("topics")}</h2>
      {terms.length > 0 && (
        <div className="term-rows">
          {terms.map((x) => (
            <a key={x.id} href={`/banks/${slug}/glossary/${x.id}`} {...newTab}><strong>{x.name}</strong><span>{t("term")}<span className="sr-only">{t("newTab")}</span></span></a>
          ))}
        </div>
      )}
      {topics.length > 0 && (
        <div className="topic-chips">
          {topics.map((x) => <a key={x.id} href={x.href} {...newTab}>{x.name}<span className="sr-only">{t("newTab")}</span></a>)}
        </div>
      )}
    </section>
  );
}
