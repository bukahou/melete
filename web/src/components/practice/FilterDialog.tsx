"use client";

import { useEffect, useRef, useState } from "react";
import { Check } from "lucide-react";
import { useTranslations } from "next-intl";

export type FilterOption = { value: string; label: string; count?: number; /** 别的叫法，检索时也认 */ aliases?: string[]; children?: FilterOption[] };

/** 选项多过这么多就给一个检索框。 */
const SEARCH_FROM = 16;

/** 名字或别的叫法里含有这几个字的选项；什么都没写就是全部。 */
export function optionsNamed(options: FilterOption[], text: string): FilterOption[] {
  const needle = text.trim().toLowerCase();
  return needle ? options.filter((o) => [o.label, ...(o.aliases ?? [])].some((name) => name.toLowerCase().includes(needle))) : options;
}

/**
 * 一组条件的选项。平时收起，点了那个条件才弹出来；勾一下列表就跟着变，⛔ 不用另外确认。
 * multiple 为假时是单选。summary 写现在符合条件的有几题。
 */
export function FilterDialog({ title, summary, options, selected, multiple, onToggle, onClose }: {
  title: string; summary: string; options: FilterOption[]; selected: readonly string[]; multiple: boolean;
  onToggle: (value: string) => void; onClose: () => void;
}) {
  const t = useTranslations("practice");
  const dialog = useRef<HTMLDialogElement>(null);
  const [find, setFind] = useState("");
  useEffect(() => dialog.current?.showModal(), []);

  const shown = optionsNamed(options, find);
  const row = (o: FilterOption, nested: boolean) => (
    <label key={o.value} className={nested ? "nested" : undefined}>
      <input type={multiple ? "checkbox" : "radio"} name="filter" className="sr-only" checked={selected.includes(o.value)} onChange={() => onToggle(o.value)} />
      <i aria-hidden className={multiple ? "" : "round-box"}><Check size={11} strokeWidth={3.5} /></i>
      <span>{o.label}</span>
      {o.count != null && <small className="num">{t("questions", { n: o.count })}</small>}
    </label>
  );

  return (
    // 点到框外面（落在 dialog 自己身上）就关
    <dialog ref={dialog} className="filter-dialog" aria-label={title} onClose={onClose} onClick={(e) => { if (e.target === dialog.current) dialog.current?.close(); }}>
      <div>
        <header>
          <b>{title}</b>
          <span aria-live="polite">{summary}</span>
          <button type="button" className="btn-quiet" onClick={() => dialog.current?.close()}>{t("done")}</button>
        </header>
        {options.length >= SEARCH_FROM && (
          <input type="search" value={find} onChange={(e) => setFind(e.target.value)} autoComplete="off"
                 placeholder={t("pickFind", { n: options.length })} aria-label={t("pickFind", { n: options.length })} />
        )}
        <div className="filter-options">
          {shown.map((o) => [row(o, false), ...(o.children ?? []).map((c) => row(c, true))])}
          {shown.length === 0 && <p>{t("pickFindNone")}</p>}
        </div>
      </div>
    </dialog>
  );
}
