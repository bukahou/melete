import { useTranslations } from "next-intl";
import { Markdown } from "@/components/Markdown";
import { TagChip } from "@/components/TagChip";
import type { AnswerClaim, PickedExplanation, Tag } from "@/lib/claims";
import { Rationale } from "./Rationale";

/**
 * 完整解析：点开才看。另放没有分歧时各方的论证，和考纲域、原理这两类标签（考点已经在右边栏）。
 * 没有请求的语言时注明给的是原文，⛔ 不静默回退。
 */
export function Explanation({ slug, explanation, rationales, tags }: {
  slug: string; explanation?: PickedExplanation; rationales: AnswerClaim[]; tags: Tag[];
}) {
  const t = useTranslations("quiz");
  const rest = tags.filter((x) => x.type !== "topic");
  return (
    <>
      {explanation && (
        <section>
          <h2 className="section-title mb-1.5">{t("explanation")}</h2>
          {!explanation.localized && <p className="mb-2 text-[0.84rem] text-muted">{t("explanationFallback")}</p>}
          <Markdown>{explanation.body}</Markdown>
        </section>
      )}
      {rationales.map((c) => <Rationale key={c.source} title={t("rationaleOf", { source: t(`source_${c.source}`) })} claim={c} />)}
      {rest.length > 0 && <div className="flex flex-wrap gap-2">{rest.map((x) => <TagChip key={x.id} tag={x} slug={slug} />)}</div>}
    </>
  );
}
