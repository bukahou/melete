import Link from "next/link";
import type { HomeT } from "./Headline";

/** 换一种练法：四个入口。domain 是这个题库的考纲域叫什么；数都由调用方给。 */
export function PracticeWays({ t, slug, domain, domains, groups }: {
  t: HomeT; slug: string; domain: string; domains: number; groups: string;
}) {
  const ways = [
    { path: "year", title: t("wayYear"), sub: groups },
    { path: "domain", title: t("wayDomain", { domain }), sub: t("wayDomainSub", { n: domains }) },
    { path: "pick", title: t("wayPick"), sub: t("wayPickSub") },
    { path: "random", title: t("wayRandom"), sub: t("wayRandomSub") },
  ];
  return (
    <section>
      <h2 className="section-title mb-1">{t("ways")}</h2>
      <div className="ways">
        {ways.map((w) => (
          <Link key={w.path} href={`/banks/${slug}/practice/${w.path}`}><strong>{w.title}</strong><small>{w.sub}</small></Link>
        ))}
      </div>
    </section>
  );
}
