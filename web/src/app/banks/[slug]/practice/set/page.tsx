import { notFound } from "next/navigation";
import { getLocale, getTranslations } from "next-intl/server";
import { Page } from "@/components/Page";
import { QuestionList } from "@/components/QuestionList";
import { StartDock } from "@/components/practice/StartDock";
import { getBank, listAxisTags, listQuestions, type QuestionSummary } from "@/lib/api";
import { orNotFound } from "@/lib/bankPage";
import { tagTypeLabel } from "@/lib/claims";
import { describeContext } from "@/lib/drillLabel";
import { contextFromSearch, drillHref, listParams, parseOrigin, practiceHref, setBackHref, type ListParams } from "@/lib/drillSpec";
import { bandStats, bandsByDomain, toQuestionItem } from "@/lib/questionSet";

export const revalidate = 0;

/** 接口一页最多给这么多题（契约 listQuestions.limit 的上限）。 */
const PAGE = 100;

/**
 * 题目列表：「历年 / 分组」「按考纲域」点进来先到这里 —— 看这一组每题做得怎样，点哪题从哪题开始。
 *
 * 列表第 i 行 = 做题页的第 i 题：同一个出处、同一个 listParams、同一个排序（后端定），⛔ 这里不自己排序、不自己过滤 ——
 * 否则点第 5 行进去做的是另一道题，而且不报错。整组一次取完：分段要看整组。
 */
export default async function SetPage({ params, searchParams }: {
  params: Promise<{ slug: string }>; searchParams: Promise<Record<string, string | string[] | undefined>>;
}) {
  const [{ slug }, sp] = await Promise.all([params, searchParams]);
  const ctx = contextFromSearch(sp);
  const origin = parseOrigin(sp.via);
  // 只有这两种入口有列表页；别的出处（随机、自选条件…）各有各的页，术语的在用语集里
  if ((ctx.mode !== "year" && ctx.mode !== "domain") || ctx.termId) notFound();

  const [t, dash, modeT, locale, bank, tags, items] = await Promise.all([
    getTranslations("practice"), getTranslations("dash"), getTranslations("mode"), getLocale(),
    orNotFound(getBank(slug)), orNotFound(listAxisTags(slug)), orNotFound(loadAll(slug, listParams(ctx))),
  ]);
  if (items.length === 0) notFound();

  const byId = new Map(tags.map((x) => [x.id, x]));
  const rows = items.map((it, i) => ({ it, i, domain: it.tagIds.find((id) => byId.get(id)?.type === "domain") }));
  const bands = bandsByDomain(rows, (r) => r.domain);
  const statText = (of: typeof rows) => {
    const s = bandStats(of.map((r) => r.it.lastCorrect));
    return t("setBandStat", { answered: s.answered, total: s.total, rate: s.rate == null ? "—" : `${s.rate}%` });
  };
  const label = describeContext(ctx, { meta: bank.meta, tags, locale, t: (k, v) => dash(k as never, v as never), mode: modeT as never });
  const way = ctx.mode === "year"
    ? { href: practiceHref(slug, "year"), label: t("wayYear") }
    : { href: practiceHref(slug, "domain"), label: t("wayDomain", { domain: tagTypeLabel(bank.meta, "domain", locale) }) };

  return (
    <Page title={label} back={setBackHref(slug, ctx, origin)} width="full" crumbs={[{ label: t("title") }, way, { label }]}>
      {bands.map((b, i) => (
        <section key={i} className="[&+&]:mt-8">
          <div className="section-head">
            <h2 className="section-title">{(b.domain != null && byId.get(b.domain)?.name) || t("setAll", { n: b.rows.length })}</h2>
            <span className="num text-[0.84rem] text-muted">{statText(b.rows)}</span>
          </div>
          <QuestionList slug={slug} context={ctx} items={b.rows.map((r) => toQuestionItem(r.it))} start={b.rows[0].i} via={origin && `set:${origin}`} />
        </section>
      ))}
      <StartDock href={drillHref(slug, ctx, { via: origin && `set:${origin}` })} label={t("startFirst")}>{t("setAll", { n: items.length })}</StartDock>
    </Page>
  );
}

/** 整组的题。第一页带着总数，其余几页一起取。 */
async function loadAll(slug: string, params: ListParams): Promise<QuestionSummary[]> {
  const page = (offset: number) => listQuestions(slug, { ...params, limit: PAGE, offset, fresh: true });
  const first = await page(0);
  const rest = await Promise.all(Array.from({ length: Math.ceil(first.total / PAGE) - 1 }, (_, i) => page((i + 1) * PAGE)));
  return [first, ...rest].flatMap((p) => p.items);
}
