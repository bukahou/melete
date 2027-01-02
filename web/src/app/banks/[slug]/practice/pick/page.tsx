import { getLocale, getTranslations } from "next-intl/server";
import type { FilterOption } from "@/components/practice/FilterDialog";
import { PickBrowser } from "@/components/practice/PickBrowser";
import { PracticePage } from "@/components/practice/PracticePage";
import { getBank, getMyPracticePool, listAxisTags } from "@/lib/api";
import { orNotFound } from "@/lib/bankPage";
import { tagTypeLabel } from "@/lib/claims";
import { sessionLabel } from "@/lib/drillLabel";
import { outlineGroups } from "@/lib/outline";
import { rangeValue } from "@/lib/pickForm";
import { studyGroups } from "@/lib/studyGroups";

export const revalidate = 0;

const STATUSES = ["all", "wrong", "unseen", "bookmarked", "contested"] as const;

/** 自选条件：交互全在 PickBrowser，这里只准备有哪些可选 —— 考点、考纲域（带下面的分组）、范围。 */
export default async function PickPage({ params, searchParams }: {
  params: Promise<{ slug: string }>; searchParams: Promise<Record<string, string | string[] | undefined>>;
}) {
  const [{ slug }, sp] = await Promise.all([params, searchParams]);
  const [t, dash, locale, bank, tags, pool] = await Promise.all([
    getTranslations("practice"), getTranslations("dash"), getLocale(), orNotFound(getBank(slug)), orNotFound(listAxisTags(slug)), orNotFound(getMyPracticePool(slug)),
  ]);
  const count = (x: { questionCount?: number }) => x.questionCount ?? 0;
  const topicTags = tags.filter((x) => x.type === "topic").sort((a, b) => count(b) - count(a));
  const domains: FilterOption[] = tags.filter((x) => x.type === "domain").sort((a, b) => a.value.localeCompare(b.value)).map((d) => ({
    value: String(d.id), label: d.name, count: count(d),
    // 一个分组的值是它下面几个考点的 id；一题只挂一个考点，题数就是相加
    children: outlineGroups(bank.meta, d.value, topicTags, (x) => x.value)
      .map((g) => ({ value: g.topics.map((x) => x.id).join(","), label: g.name, count: g.topics.reduce((n, x) => n + count(x), 0) })),
  }));
  const ranges = studyGroups(bank).map(({ ctx }) => ({
    value: rangeValue(ctx),
    label: ctx.session ? sessionLabel(bank.meta, ctx.session, locale) : dash("rangeLabel", { from: ctx.noFrom ?? 1, to: ctx.noTo ?? 1 }),
  }));
  const topic = tagTypeLabel(bank.meta, "topic", locale), domain = tagTypeLabel(bank.meta, "domain", locale);

  const initial = new URLSearchParams();
  for (const [k, v] of Object.entries(sp)) for (const x of Array.isArray(v) ? v : v != null ? [v] : []) initial.append(k, x);

  return (
    <PracticePage bank={bank} way="pick" pool={pool}>
      <PickBrowser slug={slug} featuredOnly={pool.featuredOnly} initial={initial.toString()} statuses={STATUSES.map((s) => ({ value: s, label: dash(`status_${s}`) }))}
                   facets={{
                     topics: { title: topic, any: t("pickTopic", { topic }), options: topicTags.map((x) => ({ value: String(x.id), label: x.name, count: count(x), aliases: x.aliases })) },
                     domains: { title: domain, any: t("pickDomain", { domain }), options: domains },
                     range: { title: t("pickRangeTitle"), any: t("pickRange"), options: ranges },
                   }} />
    </PracticePage>
  );
}
