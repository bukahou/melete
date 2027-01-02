import { notFound, redirect } from "next/navigation";
import { getTerm } from "@/lib/api";
import { idFromPath, orNotFound } from "@/lib/bankPage";
import { glossaryHref } from "@/lib/glossary";

export const revalidate = 0;

/** 一个术语的地址：做题页、以前存下的链接用它。到用语集里打开，左边停在它所在的分类。 */
export default async function TermPage({ params }: { params: Promise<{ slug: string; id: string }> }) {
  const { slug, id } = await params;
  const term = await orNotFound(getTerm(idFromPath(id)));
  if (term.bankSlug !== slug) notFound();
  redirect(glossaryHref(slug, { c: term.category, term: term.id }));
}
