import { useTranslations } from "next-intl";
import { CoverArt } from "@/components/cover/CoverArt";
import type { QuestionLesson, QuestionTerm, TopicCover } from "@/lib/claims";
import { lessonHref } from "@/lib/drillSpec";

/** 一个考点标签和去练它的地址。 */
export type TopicLink = { id: number; name: string; href: string; cover?: TopicCover };

/**
 * 术语（去查）与考点（去练）都开新的标签页：查完回来这道题还在原来的样子；
 * 在同一页里走开，答过的状态就没了，再答会多记一条。
 */
const NEW_TAB = { target: "_blank", rel: "noopener" };

/** 这题考哪几个考点，各带自己的封面。 */
export function TopicChips({ topics }: { topics: TopicLink[] }) {
  const t = useTranslations("quiz");
  return topics.map((x) => (
    <a key={x.id} href={x.href} {...NEW_TAB} className="topic-chip">
      <span className="chip-cover"><CoverArt cover={x.cover} framing="square" /></span>{x.name}<span className="sr-only">{t("newTab")}</span>
    </a>
  ));
}

/** 这题属于哪一课，和沾到的别的课。点了去「按课练」里的那一课。没有课的题库整块不出现。 */
export function QuestionLessons({ slug, lessons }: { slug: string; lessons: QuestionLesson[] }) {
  const t = useTranslations("quiz");
  if (lessons.length === 0) return null;
  const rows = [
    { label: t("lessonOf"), of: lessons.filter((x) => x.main) },
    { label: t("lessonNear"), of: lessons.filter((x) => !x.main) },
  ];
  return (
    <div className="question-lessons">
      {rows.filter((r) => r.of.length > 0).map(({ label, of }) => (
        <p key={label}>{label}{of.map((x) => <a key={x.key} href={lessonHref(slug, x.key)} {...NEW_TAB}>{x.title}<span className="sr-only">{t("newTab")}</span></a>)}</p>
      ))}
    </div>
  );
}

/** 这题提到的术语。一个都没有就整块不出现。 */
export function QuestionTerms({ slug, terms }: { slug: string; terms: QuestionTerm[] }) {
  const t = useTranslations("quiz");
  if (terms.length === 0) return null;
  return (
    <section className="panel term-rows">
      <h2>{t("terms")}</h2>
      {terms.map((x) => (
        <a key={x.id} href={`/banks/${slug}/glossary/${x.id}`} {...NEW_TAB}><strong>{x.name}</strong><span>{t("term")}<span className="sr-only">{t("newTab")}</span></span></a>
      ))}
    </section>
  );
}
