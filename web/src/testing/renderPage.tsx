import type { ReactNode } from "react";
import { NextIntlClientProvider } from "next-intl";
import { prerender } from "react-dom/static";
import ja from "../messages/ja.json";
import zh from "../messages/zh.json";

/** 把一块画面（可以含服务端的异步组件）画成字符串，再拆出读得到的字、链接去哪。测试用。 */
export async function renderPage(node: ReactNode, locale: "zh" | "ja" = "zh") {
  const { prelude } = await prerender(<NextIntlClientProvider locale={locale} messages={{ zh, ja }[locale]} timeZone="UTC">{node}</NextIntlClientProvider>);
  const html = (await new Response(prelude).text()).replace(/<!--.*?-->/g, "");
  const attr = (s: string) => s.replaceAll("&amp;", "&");
  return {
    html,
    text: html.replace(/<[^>]+>/g, " ").replace(/\s+/g, " ").trim(),
    links: [...html.matchAll(/<a\b([^>]*)>(.*?)<\/a>/g)].map(([, attrs, inner]) => ({
      href: attr(/href="([^"]*)"/.exec(attrs)?.[1] ?? ""),
      name: /aria-label="([^"]*)"/.exec(attrs)?.[1] ?? inner.replace(/<[^>]+>/g, " ").replace(/\s+/g, " ").trim(),
      current: /aria-current="([^"]*)"/.exec(attrs)?.[1],
    })),
  };
}
