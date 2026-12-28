import type { Tier } from "@/lib/claims";

/** 档位的小标签；label 由用的地方按语言给。 */
export function TierPill({ tier, label }: { tier: Tier; label: string }) {
  const style =
    tier === "admin" ? "bg-ink text-raise" :
    tier === "advanced" ? "bg-accent-soft text-accent-ink" :
    "bg-line-2 text-muted";
  return <span className={`shrink-0 rounded-full px-2.5 py-0.5 text-[0.72rem] font-semibold ${style}`}>{label}</span>;
}
