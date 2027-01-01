import { useTranslations } from "next-intl";
import { Markdown } from "@/components/Markdown";
import type { AnswerClaim } from "@/lib/claims";

/** 一条理由：标题 + 正文。没有请求的语言时注明给的是原文，⛔ 不静默回退。 */
export function Rationale({ title, claim }: { title: string; claim: AnswerClaim }) {
  const t = useTranslations("quiz");
  return (
    <div className="why">
      <h3 className="font-semibold">{title}</h3>
      {claim.rationaleLocalized === false && <p className="text-[0.8rem] text-muted">{t("rationaleFallback")}</p>}
      <Markdown>{claim.rationale ?? ""}</Markdown>
    </div>
  );
}
