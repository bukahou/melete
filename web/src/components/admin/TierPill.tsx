import type { Tier } from "@/lib/claims";

/** 档位的小标签；label 由用的地方按语言给。 */
export function TierPill({ tier, label }: { tier: Tier; label: string }) {
  return <span className="tag" data-tone={tier === "basic" ? undefined : "strong"}>{label}</span>;
}
