"use client";

import { useState } from "react";
import { Bookmark } from "lucide-react";
import { useTranslations } from "next-intl";

/**
 * 收藏按钮：不懂、靠猜的题留个记号。想用的人用，只管做题的人不受影响，所以它安静、⛔ 不抢「下一题」。
 *
 * look：icon 列表的一行里，只有图标；bar 做题页顶上的圆钮，平时只有图标；button 普通页面上的描边按钮。
 * 点了立刻变，失败再退回并说出来 —— 点了没反应的话，人会再点一次，结果正好把它取消掉。
 */
export function BookmarkToggle({ questionId, initial, look, onChange }: {
  questionId: number; initial: boolean; look: "icon" | "bar" | "button";
  /** 存上之后才叫：收藏列表据此知道哪一题已经不在里面了 */
  onChange?: (on: boolean) => void;
}) {
  const t = useTranslations("bookmark");
  const [on, setOn] = useState(initial);
  const [busy, setBusy] = useState(false);
  const [failed, setFailed] = useState(false);

  async function toggle() {
    if (busy) return;
    const next = !on;
    setOn(next);
    setBusy(true);
    setFailed(false);
    try {
      const res = await fetch(`/api/bookmarks/${questionId}`, { method: next ? "PUT" : "DELETE" });
      if (!res.ok) throw new Error(String(res.status));
      onChange?.(next);
    } catch {
      setOn(!next);
      setFailed(true);
    } finally {
      setBusy(false);
    }
  }

  const label = failed ? t("failed") : on ? t("on") : t("off");
  const styles = {
    icon: `grid size-11 shrink-0 place-items-center rounded-full ${on ? "text-accent-ink" : "text-muted hover:text-ink"} ${failed ? "ring-1 ring-warn" : ""}`,
    bar: `round-button ml-auto ${on ? "text-accent-ink" : ""}`,
    button: `btn-quiet ${on ? "text-accent-ink" : ""}`,
  };
  return (
    <button type="button" onClick={toggle} aria-pressed={on} aria-label={look === "button" ? undefined : label}
            title={failed ? t("failed") : on ? t("remove") : t("add")} className={styles[look]}>
      <Bookmark size={18} strokeWidth={1.7} fill={on ? "currentColor" : "none"} aria-hidden />
      {(look === "button" || (look === "bar" && failed)) && <span>{label}</span>}
    </button>
  );
}
