import { getLocale, getTranslations } from "next-intl/server";
import { Glossary } from "@/components/glossary/Glossary";
import { SceneHead } from "@/components/SceneHead";
import { getBank, listTerms } from "@/lib/api";
import { optional, orNotFound } from "@/lib/bankPage";
import { glossarySections, glossaryTerms, glossaryView, openSection } from "@/lib/glossary";
import { loadTermSheet } from "@/lib/termSheet";

export const revalidate = 0;

/** 用语集：一页。挑哪些、点开了哪个都在地址里，之后的切换都在浏览器里做；这里画第一屏。 */
export default async function GlossaryPage({ params, searchParams }: {
  params: Promise<{ slug: string }>; searchParams: Promise<Record<string, string | string[] | undefined>>;
}) {
  const [{ slug }, sp] = await Promise.all([params, searchParams]);
  const [t, locale, bank, all] = await Promise.all([getTranslations("glossary"), getLocale(), orNotFound(getBank(slug)), orNotFound(listTerms(slug))]);
  const terms = glossaryTerms(all, locale);
  const sections = glossarySections(bank.meta, all, locale, { general: t("general"), other: t("other") });
  const view = glossaryView({ get: (k) => [sp[k]].flat()[0] ?? null });
  // 选中的取不到（术语重导过、链接旧了）也照样给目录
  const sheet = view.term ? await optional(loadTermSheet(slug, view.term, locale)) : undefined;
  // 背后是正在看的那个大类的封面
  const section = sections.find((s) => s.key === openSection(sections, view)) ?? sections.find((s) => s.cover);

  return (
    <>
      <SceneHead cover={section?.cover} title={t("title")} count={terms.length > 0 ? t("total", { n: terms.length }) : undefined} sub={t(terms.length > 0 ? "summary" : "empty")} />
      {terms.length > 0 && <Glossary slug={slug} terms={terms} sections={sections} initialSheet={sheet} />}
    </>
  );
}
