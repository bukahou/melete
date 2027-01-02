"use client";

import Form from "next/form";
import { useEffect, useRef } from "react";
import { Search } from "lucide-react";
import { useTranslations } from "next-intl";
import { TERM_QUERY_ID, isTyping } from "@/lib/keyboard";

/** 顶栏的「查术语」：回车带着检索词去用语集（那里是本地即时检索）；在任何页面按 / 就能开始打字，用语集里按 / 到它自己的检索框。 */
export function TermSearch({ bank }: { bank: string }) {
  const t = useTranslations("nav");
  const input = useRef<HTMLInputElement>(null);

  useEffect(() => {
    const focusOnSlash = (e: KeyboardEvent) => {
      if (e.key !== "/" || e.ctrlKey || e.metaKey || e.altKey || isTyping(e.target)) return;
      e.preventDefault(); // ⛔ 不让这个斜杠自己打进去
      (document.getElementById(TERM_QUERY_ID) ?? input.current)?.focus();
    };
    document.addEventListener("keydown", focusOnSlash);
    return () => document.removeEventListener("keydown", focusOnSlash);
  }, []);

  return (
    <Form action={`/banks/${bank}/glossary`} className="find">
      <Search size={17} strokeWidth={1.8} aria-hidden />
      <input ref={input} name="q" type="search" placeholder={t("findTerm")} aria-label={t("findTerm")} autoComplete="off" required />
      <kbd aria-hidden>/</kbd>
    </Form>
  );
}
