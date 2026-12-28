"use client";

import { useEffect, useState } from "react";
import { AccountRequestError } from "@/lib/accountClient";

/**
 * 发一封带验证码的信，并数着多久之后能再发。
 *
 * @param interval 同一个地址隔多少秒才能再发（接口给的）；接口另说了要等多久的（被限频率）听它的
 */
export function useResendWait(interval: number) {
  const [until, setUntil] = useState(0);
  const [now, setNow] = useState(0);
  // 按时刻算，⛔ 不逐秒减：标签页放到后台再回来也对
  const left = Math.max(0, Math.ceil((until - now) / 1000));
  const waiting = left > 0;
  useEffect(() => {
    if (!waiting) return;
    const timer = setInterval(() => setNow(Date.now()), 500);
    return () => clearInterval(timer);
  }, [waiting]);

  /** 从 since 起再等一个间隔 */
  const waitFrom = (since: number, seconds = interval) => {
    setNow(Date.now());
    setUntil(since + seconds * 1000);
  };

  return {
    left,
    waitFrom,
    /**
     * @param sentBefore 刚往同一个地址发过：说「太频繁」时不算没做成，上一封里的码还能用
     * @returns 这一次真的发了一封
     */
    send: async (mail: () => Promise<unknown>, sentBefore = false): Promise<boolean> => {
      try {
        await mail();
        waitFrom(Date.now());
        return true;
      } catch (error) {
        const facts = error instanceof AccountRequestError ? error.facts : {};
        if (facts.reason !== "throttled") throw error;
        waitFrom(Date.now(), facts.retryAfter);
        if (!sentBefore) throw error;
        return false;
      }
    },
  };
}
