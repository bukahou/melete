"use client";

import { useState, useTransition } from "react";
import { useRouter } from "next/navigation";
import { useTranslations } from "next-intl";
import type { PracticePool } from "@/lib/claims";

/**
 * 练精选还是练全部。记在账号上，首页、练题、考点页都跟着变；只影响练什么，⛔ 不影响预计、正确率、地图这些统计。
 * 题数写的是眼前这个范围的（整个题库，或一个考点）。这个范围里一道精选都没有时没什么可换的，整块不出现。
 */
export function PoolSwitch({ pool: { featuredOnly, featuredCount, questionCount }, hint = false }: { pool: PracticePool; /** 写一句两边差在哪 */ hint?: boolean }) {
  const t = useTranslations("practice");
  const router = useRouter();
  const [saving, setSaving] = useState(false);
  const [failed, setFailed] = useState(false);
  const [refreshing, startRefresh] = useTransition();
  if (featuredCount === 0) return null;

  async function choose(wanted: boolean) {
    if (wanted === featuredOnly || saving || refreshing) return;
    setSaving(true);
    setFailed(false);
    try {
      const res = await fetch("/api/practice-pool", { method: "PUT", headers: { "content-type": "application/json" }, body: JSON.stringify({ featuredOnly: wanted }) });
      if (!res.ok) throw new Error(String(res.status));
      startRefresh(() => router.refresh());
    } catch {
      setFailed(true);
    } finally {
      setSaving(false);
    }
  }

  const options = [
    { wanted: true, label: t("poolFeatured", { n: featuredCount }) },
    { wanted: false, label: t("poolAll", { n: questionCount }) },
  ];
  return (
    <div className="pool-switch">
      <div role="group" aria-label={t("pool")} aria-busy={saving || refreshing} className="pills">
        {options.map(({ wanted, label }) => (
          <button key={label} type="button" className="pill num" aria-pressed={wanted === featuredOnly} onClick={() => choose(wanted)}>{label}</button>
        ))}
      </div>
      <p aria-live="polite">{failed ? t("poolFailed") : hint && t(featuredOnly ? "poolFeaturedHint" : "poolAllHint")}</p>
    </div>
  );
}
