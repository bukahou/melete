"use client";

import { useEffect, useState } from "react";
import type { TermSheetData } from "@/lib/termSheet";

/**
 * 选中的术语的内容。取过的留着，来回点不用再等；关上时留着刚才那个，让它好好退出去。
 */
export function useTermSheet(slug: string, id: number | undefined, initial: TermSheetData | undefined) {
  const [sheets, setSheets] = useState<ReadonlyMap<number, TermSheetData>>(() => new Map(initial && [[initial.id, initial]]));
  const [shown, setShown] = useState(initial?.id);
  const [failedId, setFailedId] = useState<number>();
  const has = id != null && sheets.has(id);

  useEffect(() => {
    if (id == null) return;
    if (has) return setShown(id);
    if (failedId === id) return;
    const ctl = new AbortController();
    void (async () => {
      try {
        const res = await fetch(`/banks/${slug}/glossary/sheet?term=${id}`, { signal: ctl.signal });
        if (!res.ok) throw new Error(String(res.status));
        const sheet: TermSheetData = await res.json();
        setSheets((now) => new Map(now).set(id, sheet));
      } catch {
        if (!ctl.signal.aborted) setFailedId(id);
      }
    })();
    return () => ctl.abort();
  }, [slug, id, has, failedId]);

  return { sheet: shown != null ? sheets.get(shown) : undefined, failed: id != null && failedId === id, retry: () => setFailedId(undefined) };
}
