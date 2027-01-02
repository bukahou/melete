"use client";

import { useEffect, useRef, useState } from "react";
import { ChevronDown, Layers } from "lucide-react";
import { useTranslations } from "next-intl";

export type FrameBank = {
  slug: string;
  name: string;
  /** 短名（考试代号一类）；题库没给时用全名 */
  shortName?: string;
};

/**
 * 正在学哪个题库，点开能换。
 *
 * 换题库是一次表单提交（与设置页同一个地址），成功后整页回到首页 ——
 * 外框、首页、各入口都跟着正在学的题库走，页内跳转换不干净。
 */
export function BankSwitch({ banks, current }: { banks: FrameBank[]; current?: string }) {
  const t = useTranslations("nav");
  const [open, setOpen] = useState(false);
  const box = useRef<HTMLDivElement>(null);
  const opener = useRef<HTMLButtonElement>(null);

  useEffect(() => {
    if (!open) return;
    const outside = (e: PointerEvent) => { if (!box.current?.contains(e.target as Node)) setOpen(false); };
    const escape = (e: KeyboardEvent) => {
      if (e.key !== "Escape") return;
      // 菜单一收，里面的焦点就没了；先放回打开它的按钮
      if (box.current?.contains(document.activeElement)) opener.current?.focus();
      setOpen(false);
    };
    document.addEventListener("pointerdown", outside);
    document.addEventListener("keydown", escape);
    return () => {
      document.removeEventListener("pointerdown", outside);
      document.removeEventListener("keydown", escape);
    };
  }, [open]);

  const now = banks.find((b) => b.slug === current);
  const label = now ? now.shortName ?? now.name : t("chooseBank");
  const others = banks.filter((b) => b.slug !== current);
  const face = <span className="min-w-0"><small>{t("studying")}</small><b>{label}</b></span>;

  return (
    <div className="bank" ref={box}>
      {others.length === 0 ? (
        <span className="bank-current">{face}</span>
      ) : (
        <button type="button" ref={opener} className="bank-current" title={label} aria-expanded={open} onClick={() => setOpen(!open)}>
          <Layers size={18} strokeWidth={1.8} aria-hidden />
          {face}
          <span className="sr-only">{t("switchBank")}</span>
          <ChevronDown size={16} strokeWidth={1.8} aria-hidden />
        </button>
      )}
      {open && (
        <form method="POST" action="/settings/bank" className="bank-menu">
          {others.map((b) => (
            <button key={b.slug} type="submit" name="bank" value={b.slug}>
              <b>{b.shortName ?? b.name}</b>
              {b.shortName && <small>{b.name}</small>}
            </button>
          ))}
        </form>
      )}
    </div>
  );
}
