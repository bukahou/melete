"use client";

import { useState } from "react";
import { useTranslations } from "next-intl";
import type { SetupCode } from "@/lib/claims";
import { Button } from "@/components/account/buttons";

/**
 * 发给本人的三样：登录名、设定码、设定页。
 *
 * ⭐ 码只在这里、只显示这一次：只在这个组件的内存里，⛔ 不进网址、浏览器存储与日志。刷新、离开就没有了，要看就重新发一个。
 */
export function SetupCodeCard({ code }: { code: SetupCode }) {
  const t = useTranslations("admin.setupCode");
  const [copied, setCopied] = useState<"yes" | "no" | null>(null);
  const rows: [string, string][] = [[t("loginName"), code.username], [t("code"), code.code], [t("page"), code.setupUrl]];
  const copy = async () => {
    try {
      await navigator.clipboard.writeText(rows.map(([label, value]) => `${label}: ${value}`).join("\n"));
      setCopied("yes");
    } catch {
      setCopied("no"); // 没给权限、不是 https：得让人知道没复制上，不然发出去的是别的东西
    }
  };
  return (
    <div className="grid grid-cols-[minmax(0,1fr)] gap-3">
      <dl>
        {rows.map(([label, value], i) => (
          <div key={label} className="flex min-h-12 items-center gap-3 border-b border-line-2 py-2 text-[0.88rem]">
            <dt className="min-w-[4.5rem] shrink-0">{label}</dt>
            <dd className={`min-w-0 flex-1 select-all [overflow-wrap:anywhere] ${i === 1 ? "font-mono font-semibold tracking-wide" : "text-muted"}`}>{value}</dd>
          </div>
        ))}
      </dl>
      <p className="text-[0.78rem] text-muted">{t("once", { hours: Math.round(code.expiresIn / 3600) })}</p>
      <Button onClick={() => void copy()}>{t("copy")}</Button>
      <p role="status" className={`min-h-5 text-center text-[0.8rem] ${copied === "no" ? "text-warn" : "text-ok"}`}>
        {copied === "yes" ? t("copied") : copied === "no" ? t("copyFailed") : ""}
      </p>
    </div>
  );
}
