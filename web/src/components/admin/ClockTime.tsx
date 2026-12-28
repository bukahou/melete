"use client";

import { useLocale } from "next-intl";
import { useSyncExternalStore } from "react";

const never = () => () => {};

/**
 * 一个时刻，按看的人自己的时区显示：今天的只写几点几分，别的带上日期。
 * 服务端不知道人在哪个时区，先空着，到浏览器里再填上。
 */
export function ClockTime({ at }: { at: string }) {
  const locale = useLocale();
  const text = useSyncExternalStore(never, () => clock(new Date(at), locale), () => null);
  return <time dateTime={at} className="tabular-nums">{text ?? "--:--"}</time>;
}

function clock(at: Date, locale: string): string {
  const time = { hour: "2-digit", minute: "2-digit", hourCycle: "h23" } as const;
  const today = at.toDateString() === new Date().toDateString();
  return new Intl.DateTimeFormat(locale, today ? time : { month: "numeric", day: "numeric", ...time }).format(at);
}
