"use client";

import { useEffect, useState } from "react";
import { useLocale } from "next-intl";
import { recentTime, timeAgo } from "@/lib/format";

/**
 * 一个时刻，按看的人所在的时区写。服务端不知道那是哪个时区，先写相对时间（几小时前），到了浏览器再换成「昨天 21:40」。
 */
export function LocalTime({ iso }: { iso: string }) {
  const locale = useLocale();
  const [text, setText] = useState(() => timeAgo(iso, locale));
  useEffect(() => setText(recentTime(new Date(iso), new Date(), locale)), [iso, locale]);
  return <time dateTime={iso} suppressHydrationWarning>{text}</time>;
}
