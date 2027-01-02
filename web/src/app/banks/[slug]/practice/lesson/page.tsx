import Link from "next/link";
import { notFound } from "next/navigation";
import { getTranslations } from "next-intl/server";
import { PracticePage } from "@/components/practice/PracticePage";
import { getBank, getBankLessons } from "@/lib/api";
import { orNotFound } from "@/lib/bankPage";
import type { Lesson } from "@/lib/claims";
import { drillHref } from "@/lib/drillSpec";

export const revalidate = 0;

/** 按课练：考纲域 → 任务 → 课，点课名从第一道没做过的开始。每一课的锚点就是它的 key。没有课的题库没有这一页。 */
export default async function LessonPage({ params }: { params: Promise<{ slug: string }> }) {
  const { slug } = await params;
  const [t, bank, { domains, practicePool }] = await Promise.all([getTranslations("practice"), orNotFound(getBank(slug)), orNotFound(getBankLessons(slug))]);
  if (domains.length === 0) notFound();
  const sum = (of: Lesson[], count: (l: Lesson) => number) => of.reduce((n, l) => n + count(l), 0);
  return (
    <PracticePage bank={bank} way="lesson" pool={practicePool}>
      <nav aria-label={t("lessonOutline")} className="pills mt-6">
        {domains.map((d) => <a key={d.number} href={`#domain-${d.number}`} className="pill">{d.name}<small className="num">{d.tasks.reduce((n, x) => n + x.lessons.length, 0)}</small></a>)}
      </nav>
      {domains.map((d) => (
        <section key={d.number} id={`domain-${d.number}`} className="home-section">
          <div className="section-head"><h2>{d.name}</h2></div>
          {d.tasks.map((task) => (
            <section key={task.code} className="lesson-task">
              <h3>{task.name}<small className="num">{t("taskLessons", { lessons: task.lessons.length, count: sum(task.lessons, (l) => l.questionCount) })}</small></h3>
              <ul className="lesson-rows">{task.lessons.map((l) => <LessonRow key={l.key} t={t} slug={slug} lesson={l} />)}</ul>
            </section>
          ))}
        </section>
      ))}
    </PracticePage>
  );
}

/** 一课一行：课名与讲什么，几题几精选，做过几题对多少。还没有题的课点不了。 */
function LessonRow({ t, slug, lesson: l }: { t: Awaited<ReturnType<typeof getTranslations<"practice">>>; slug: string; lesson: Lesson }) {
  const name = <><strong>{l.title}</strong><span>{l.scope}</span></>;
  return (
    <li id={l.key}>
      {l.practiceCount > 0 ? <Link href={drillHref(slug, l.practice, { i: l.practiceOffset })} prefetch={false}>{name}</Link> : <div>{name}</div>}
      <small className="num">
        {l.questionCount === 0 ? t("lessonNone") : <>
          <span>{t("lessonCounts", { count: l.questionCount, featured: l.featuredCount })}</span>
          <span>{l.answeredCount === 0 ? t("doneNone") : t("lessonDone", { answered: l.answeredCount, rate: l.rate ?? 0 })}</span>
        </>}
      </small>
    </li>
  );
}
