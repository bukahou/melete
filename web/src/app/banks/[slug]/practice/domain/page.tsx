import { getTranslations } from "next-intl/server";
import { DomainCard, type DomainPart } from "@/components/practice/DomainCard";
import { PracticePage } from "@/components/practice/PracticePage";
import { CellLegend } from "@/components/practice/QuestionCells";
import { getBank, getMyTagStats, listBankTags, listQuestionStatuses, summarizeQuestions } from "@/lib/api";
import { orNotFound } from "@/lib/bankPage";
import { tagWeight, type BankDetail, type Tag, type TagStat } from "@/lib/claims";
import { listParams, setHref } from "@/lib/drillSpec";
import { outlineGroups } from "@/lib/outline";

export const revalidate = 0;

/**
 * 按考纲域：一块一个考纲域，点进去是它的题目列表。
 * 考纲再往下分的题库（bank.meta.topicTree），下面两层列在里面；一个分组 = 它下面几个考点的并集，分组本身不是标签。
 */
export default async function DomainPage({ params }: { params: Promise<{ slug: string }> }) {
  const { slug } = await params;
  const [t, bank] = await Promise.all([getTranslations("practice"), orNotFound(getBank(slug))]);
  const [tags, topics] = await Promise.all([listBankTags(slug, "domain"), bank.meta.topicTree ? getMyTagStats("topic", 0, slug) : []]);
  const domains = [...tags].sort((a, b) => a.value.localeCompare(b.value));
  const [sets, parts] = await Promise.all([
    Promise.all(domains.map((d) => listQuestionStatuses(slug, listParams({ mode: "domain", tagIds: [d.id] })))),
    Promise.all(domains.map((d) => partsOf(bank, d, topics))),
  ]);
  const weighted = domains.some((d) => tagWeight(bank.meta, d) != null);

  return (
    <PracticePage bank={bank} way="domain" sub={t(weighted ? "domainSubWeighted" : "domainSub", { n: domains.length })}>
      <CellLegend />
      <div className={bank.meta.topicTree ? "domain-cards one-column" : "domain-cards"}>
        {domains.map((d, i) => (
          <DomainCard key={d.id} title={d.name} href={setHref(slug, { mode: "domain", tagIds: [d.id] })} weight={tagWeight(bank.meta, d)} set={sets[i]} parts={parts[i]} />
        ))}
      </div>
    </PracticePage>
  );
}

/** 一个考纲域下面的分组与考点。分组没有现成的统计，逐个问小结（几个到十几个）。 */
async function partsOf(bank: BankDetail, domain: Tag, topics: TagStat[]): Promise<DomainPart[]> {
  const href = (tagIds: number[]) => setHref(bank.slug, { mode: "domain", tagIds });
  return Promise.all(outlineGroups(bank.meta, domain.value, topics, (x) => x.value).map(async (g) => {
    const tagIds = g.topics.map((x) => x.tagId);
    return {
      title: g.name, href: href(tagIds), counts: await summarizeQuestions(bank.slug, listParams({ mode: "domain", tagIds })),
      parts: g.topics.map((x) => ({ title: x.name, href: href([x.tagId]), counts: { total: x.questionCount, answered: x.total, wrong: x.wrong } })),
    };
  }));
}
