"use client";

import { useTransition } from "react";
import { useRouter } from "next/navigation";
import { LOCALES, LOCALE_LABEL, type Locale } from "@/i18n/locales";

/**
 * 换语言。
 *
 * ⚠️ 切换必须走服务端（POST /settings/language），⛔ 不能只在浏览器写 cookie：
 * 页面是服务端画的，文案在那里就已经定了；写完之后 router.refresh() 重新取一遍。
 *
 * 用 <select> 而不是自造下拉：键盘、读屏、手机的原生选择器都现成。
 */
export function LanguageSwitcher({ current }: { current: Locale }) {
  const router = useRouter();
  const [pending, startTransition] = useTransition();

  function change(next: string) {
    if (next === current) return;
    startTransition(async () => {
      await fetch("/settings/language", {
        method: "POST",
        headers: { "content-type": "application/json" },
        body: JSON.stringify({ locale: next }),
      });
      router.refresh();
    });
  }

  return (
    <select value={current} disabled={pending} onChange={(e) => change(e.target.value)} aria-label={LOCALE_LABEL[current]}
            className="min-h-9 cursor-pointer rounded-lg border-[1.5px] border-line bg-paper px-2.5 text-[0.9rem]">
      {LOCALES.map((l) => <option key={l} value={l}>{LOCALE_LABEL[l]}</option>)}
    </select>
  );
}
