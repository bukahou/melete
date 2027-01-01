import Link from "next/link";
import type { TopicMap } from "@/lib/claims";
import { drillHref } from "@/lib/drillSpec";
import type { HomeT } from "./Headline";

/**
 * 最该先补的几块：做过的里面错得多的，直接重做那几道错题；
 * 做过的题还不够看出哪里弱时，接口给的是题最多的几块，那就去练。
 */
export function WeakestTopics({ t, slug, weakest }: { t: HomeT; slug: string; weakest: TopicMap["weakest"] }) {
  if (weakest.topics.length === 0) return null;
  const byMistakes = weakest.basis === "mistakes";
  return (
    <section>
      <div className="section-head"><h2 className="section-title">{t(byMistakes ? "weakest" : "largest", { n: weakest.topics.length })}</h2></div>
      <ol className="weakest">
        {weakest.topics.map((topic, i) => (
          <li key={topic.tagIds.join()}>
            <span className="rank" aria-hidden>{i + 1}</span>
            <div className="min-w-0">
              <strong>{topic.name}</strong>
              <p>{byMistakes ? t("weakestDetail", { seen: topic.seenCount, wrong: topic.wrongCount }) : t("questions", { n: topic.questionCount })}</p>
            </div>
            <Link className="text-link" aria-label={`${topic.name}${t("comma")}${t(byMistakes ? "redo" : "practise")}`}
                  href={drillHref(slug, byMistakes ? { mode: "pick", status: "wrong", tagIds: topic.tagIds } : { mode: "domain", tagIds: topic.tagIds }, { via: "home" })}>
              {t(byMistakes ? "redo" : "practise")}
            </Link>
          </li>
        ))}
      </ol>
    </section>
  );
}
