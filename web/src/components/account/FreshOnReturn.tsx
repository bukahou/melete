"use client";

import { useEffect } from "react";

/**
 * 后退回到这一页时，浏览器可能把整页从内存里恢复出来，页面不知道这期间已经登录了。
 * 重新打开一次：登录着的由 proxy 直接送走，没登录的照样看到这一页。
 */
export function FreshOnReturn() {
  useEffect(() => {
    const reload = (e: PageTransitionEvent) => { if (e.persisted) window.location.reload(); };
    window.addEventListener("pageshow", reload);
    return () => window.removeEventListener("pageshow", reload);
  }, []);
  return null;
}
