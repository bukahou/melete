import type { TopicMap } from "@/lib/claims";
import type { HomeT } from "./Headline";

/** 各考纲域做了多少。label 是这个题库的考纲域叫什么。 */
export function DomainProgress({ t, label, domains }: { t: HomeT; label: string; domains: TopicMap["domains"] }) {
  if (domains.length === 0) return null;
  return (
    <section>
      <div className="section-head"><h2 className="section-title">{t("domains", { n: domains.length, domain: label })}</h2></div>
      <div className="domains">
        {domains.map((d) => (
          <div key={d.tagId}>
            <span>{d.name}<i className="num not-italic">{d.seenCount} / {d.questionCount}</i></span>
            <span className="bar"><span style={{ width: `${d.questionCount > 0 ? (d.seenCount / d.questionCount) * 100 : 0}%` }} /></span>
          </div>
        ))}
      </div>
    </section>
  );
}
