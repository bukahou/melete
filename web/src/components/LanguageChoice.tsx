"use client";

import { useState, useTransition, type FormEvent } from "react";
import { useRouter } from "next/navigation";
import { useTranslations } from "next-intl";
import { LOCALES, LOCALE_LABEL, type Locale } from "@/i18n/locales";

/**
 * 换语言：每种语言一个按钮，用它自己的文字写。
 *
 * ⚠️ 切换必须走服务端，⛔ 不能只在浏览器写 cookie：页面是服务端画的，文案在那里就已经定了。
 * 有脚本时写完重新取一遍，填到一半的表单还在；没有脚本时整页提交，回到 returnTo。
 */
export function LanguageChoice({ current, returnTo, label }: { current: Locale; returnTo: string; label: string }) {
  const t = useTranslations("common");
  const router = useRouter();
  const [failed, setFailed] = useState(false);
  const [pending, startTransition] = useTransition();

  const change = (e: FormEvent<HTMLFormElement>) => {
    const next = ((e.nativeEvent as SubmitEvent).submitter as HTMLButtonElement | null)?.value;
    if (!next) return; // 认不出按的是哪个：让浏览器自己提交
    e.preventDefault();
    if (next === current || pending) return;
    startTransition(async () => {
      const res = await fetch("/settings/language", { method: "POST", headers: { "content-type": "application/json" }, body: JSON.stringify({ locale: next }) }).catch(() => null);
      setFailed(!res?.ok);
      if (res?.ok) router.refresh();
    });
  };

  return (
    <form method="POST" action="/settings/language-form" onSubmit={change} className="segments" role="group" aria-label={label} aria-busy={pending}>
      <input type="hidden" name="return" value={returnTo} />
      {LOCALES.map((locale) => (
        <button key={locale} type="submit" name="locale" value={locale} lang={locale} aria-pressed={locale === current}>{LOCALE_LABEL[locale]}</button>
      ))}
      {failed && <small role="alert">{t("languageFailed")}</small>}
    </form>
  );
}
