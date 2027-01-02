"use client";

import { usePathname, useSearchParams } from "next/navigation";
import { useEffect, useState } from "react";
import { PAGE_CHANGE_STARTS, leavesPage } from "@/lib/pageChange";

/** 比这还快就到了的不画，免得每点一下都闪 */
const SHOW_AFTER_MS = 200;
/** 去的那一页又把人带回原处时，地址没有变过，靠它收场 */
const GIVE_UP_MS = 15_000;

/**
 * 页内跳转时顶上的一条细线：新的一页取回来之前旧的一页还在，没有它就像没点中。
 *
 * ⛔ 不用 loading.tsx：有了它，响应在页面算完之前就已经开始发，「找不到」会变成 200，
 * 登录失效的重定向也只能等脚本来做。
 */
export function PageProgress() {
  const address = `${usePathname()}?${useSearchParams()}`;
  /** 正在离开哪个地址；地址一变就不成立了 */
  const [leaving, setLeaving] = useState<string>();

  useEffect(() => {
    let show = 0, giveUp = 0;
    const start = (e: Event) => {
      clearTimeout(show);
      clearTimeout(giveUp);
      if (!leavesPage((e as CustomEvent<string>).detail, location.href)) return;
      show = window.setTimeout(() => setLeaving(address), SHOW_AFTER_MS);
      giveUp = window.setTimeout(() => setLeaving(undefined), GIVE_UP_MS);
    };
    window.addEventListener(PAGE_CHANGE_STARTS, start);
    return () => {
      window.removeEventListener(PAGE_CHANGE_STARTS, start);
      clearTimeout(show);
      clearTimeout(giveUp);
    };
  }, [address]);

  return leaving === address && <div className="page-progress" aria-hidden />;
}
