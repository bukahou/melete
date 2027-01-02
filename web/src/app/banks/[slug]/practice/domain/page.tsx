import { getLocale } from "next-intl/server";
import { nameLang } from "@/components/home/text";
import { DomainCard, type DomainPart } from "@/components/practice/DomainCard";
import { PracticePage } from "@/components/practice/PracticePage";
import { getBank, getMyHome, getMyTagStats, listBankTags, summarizeQuestions } from "@/lib/api";
import { orNotFound } from "@/lib/bankPage";
import type { BankDetail, PracticePool, TagStat } from "@/lib/claims";
import { inPool, listParams, setHref, topicHref } from "@/lib/drillSpec";
import { outlineGroups } from "@/lib/outline";

export const revalidate = 0;

/**
 * 按考纲域：一张封面一个考纲域，点进去是它的题目。
 * 考纲再往下分的题库（bank.meta.topicTree），下面两层列在旁边；一个分组 = 它下面几个考点的并集，分组本身不是标签。
 */
export default async function DomainPage({ params }: { params: Promise<{ slug: string }> }) {
  const { slug } = await params;
  const [locale, bank, { map, practicePool }] = await Promise.all([getLocale(), orNotFound(getBank(slug)), orNotFound(getMyHome(slug))]);
  const [tags, topics] = bank.meta.topicTree ? await Promise.all([listBankTags(slug, "domain"), getMyTagStats("topic", 0, slug)]) : [[], []];
  const valueOf = new Map(tags.map((x) => [x.id, x.value]));
  const parts = await Promise.all(map.domains.map((d) => partsOf(bank, valueOf.get(d.tagId), topics, practicePool)));
  return (
    <PracticePage bank={bank} way="domain" pool={practicePool}>
      <div className={parts.some((p) => p.length > 0) ? "domain-list" : "domain-cards"}>
        {map.domains.map((d, i) => (
          <DomainCard key={d.tagId} domain={d} lang={nameLang(d.localized, locale, bank.locale)} href={setHref(slug, inPool({ mode: "domain", tagIds: [d.tagId] }, practicePool))} parts={parts[i]} />
        ))}
      </div>
    </PracticePage>
  );
}

/** 一个考纲域下面的分组与考点，做得怎样按全部的题算。分组没有现成的统计，逐个问小结（几个到十几个）。 */
async function partsOf(bank: BankDetail, domain: string | undefined, topics: TagStat[], pool: PracticePool): Promise<DomainPart[]> {
  if (!domain) return [];
  return Promise.all(outlineGroups(bank.meta, domain, topics, (x) => x.value).map(async (g) => {
    const context = { mode: "domain" as const, tagIds: g.topics.map((x) => x.tagId) };
    return {
      title: g.name, href: setHref(bank.slug, inPool(context, pool)), counts: await summarizeQuestions(bank.slug, listParams(context)),
      parts: g.topics.map((x) => ({ title: x.name, href: topicHref(bank.slug, { tagIds: [x.tagId] }), counts: { total: x.questionCount, answered: x.total, wrong: x.wrong } })),
    };
  }));
}
