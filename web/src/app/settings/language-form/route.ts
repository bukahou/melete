import { NextResponse } from "next/server";
import { oidc } from "@/lib/auth";
import { safeReturnPath } from "@/lib/session";
import { LOCALE_COOKIE, isLocale } from "@/i18n/locales";

/**
 * 没有脚本时换语言：整页提交，写好 cookie 回到原来那一页（return）。
 *
 * 有脚本时走的是 /settings/language（JSON，不离开当前页）。两者写的是同一个 cookie。
 */
export async function POST(req: Request) {
  const form = await req.formData();
  const locale = String(form.get("locale") ?? "");
  // ⚠️ 基址取 oidc.origin，⛔ 不用 req.url —— standalone 模式下它是 0.0.0.0，会把人送到一个不存在的地址
  const res = NextResponse.redirect(new URL(safeReturnPath(String(form.get("return") ?? ""), "/me"), oidc.origin), 303); // 303：POST → GET，刷新不重复提交
  if (isLocale(locale)) {
    res.cookies.set(LOCALE_COOKIE, locale, {
      path: "/",
      maxAge: 60 * 60 * 24 * 365,
      sameSite: "lax",
      secure: oidc.origin.startsWith("https"),
    });
  }
  return res;
}
