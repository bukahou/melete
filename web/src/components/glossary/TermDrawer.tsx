"use client";

import { useEffect, useRef } from "react";
import { X } from "lucide-react";
import { useTranslations } from "next-intl";

/**
 * 装术语详情的那一层：电脑上从右边出来，手机上占满一页。开着还是关着只看地址里有没有选中的术语，
 * 所以按 Esc、点外面、点叉都只是说一声 onClose，由地址变了再关。
 */
export function TermDrawer({ open, label, onClose, children }: { open: boolean; label?: string; onClose: () => void; children: React.ReactNode }) {
  const t = useTranslations("glossary");
  const dialog = useRef<HTMLDialogElement>(null);
  useEffect(() => {
    const box = dialog.current!;
    if (open && !box.open) box.showModal();
    if (!open && box.open) box.close();
    // 开着的时候下面那一页不跟着滚
    document.documentElement.style.overflow = open ? "hidden" : "";
    return () => { document.documentElement.style.overflow = ""; };
  }, [open]);
  return (
    <dialog ref={dialog} className="term-drawer" aria-label={label} onCancel={(e) => { e.preventDefault(); onClose(); }}
            onClick={(e) => { if (e.target === dialog.current) onClose(); }}>
      <div>
        <button type="button" className="round-button term-close" onClick={onClose} aria-label={t("close")}><X size={18} aria-hidden /></button>
        {children}
      </div>
    </dialog>
  );
}
