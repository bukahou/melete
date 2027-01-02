import type { Metadata } from "next";
import { NextIntlClientProvider } from "next-intl";
import { getLocale, getTranslations } from "next-intl/server";
import { Bricolage_Grotesque, Geist, Geist_Mono } from "next/font/google";
import { cookies, headers } from "next/headers";
import { unstable_rethrow } from "next/navigation";
import { AppFrame } from "@/components/frame/AppFrame";
import { GuestShell } from "@/components/GuestShell";
import { getMyProfile, listBanks, resolveStudyBank } from "@/lib/api";
import { readAccessToken } from "@/lib/session";
import { THEME_COOKIE, themeFromCookie } from "@/lib/theme";
import "./globals.css";

// 英文与数字的字体（展示字体只用一种字重）。构建时下载、与页面同源提供，⛔ 浏览器不连 Google
const geist = Geist({ subsets: ["latin"], variable: "--font-geist", display: "swap" });
const bricolage = Bricolage_Grotesque({ subsets: ["latin"], weight: "800", variable: "--font-bricolage", display: "swap" });
const geistMono = Geist_Mono({ subsets: ["latin"], variable: "--font-geist-mono", display: "swap", preload: false });

// ⚠️ metadata 也要跟着语言走 —— 标题会进浏览器标签页与分享卡片。
// 用 generateMetadata（函数）而不是常量：常量在构建期求值，拿不到请求的语言。
export async function generateMetadata(): Promise<Metadata> {
  const t = await getTranslations("brand");
  return {
    title: { default: t("metaTitle"), template: "%s · Melete" },
    description: t("metaDescription"),
  };
}

/** 外框要的三样。取不到哪样就少画哪样，⛔ 不为外框让整页打不开。 */
async function loadFrame() {
  const optional = <T,>(p: Promise<T>) => p.catch((e): undefined => { unstable_rethrow(e); return undefined; });
  const [profile, banks, bank] = await Promise.all([optional(getMyProfile()), optional(listBanks()), optional(resolveStudyBank())]);
  return {
    user: profile && { name: profile.displayName, avatarUrl: profile.avatarUrl },
    banks: (banks ?? []).map((b) => ({ slug: b.slug, name: b.name, shortName: b.meta.shortName })),
    bank,
  };
}

export default async function RootLayout({ children }: { children: React.ReactNode }) {
  // 登录这一族页面（/auth/）一律画成弹窗，不管登录着没有：登录着的人也会打开找回、设定密码，
  // 而且那时手里的登录可能已经失效 —— ⛔ 不能为了画外框去取资料，一失效就把人从这一页带走。
  const path = (await headers()).get("x-pathname") ?? "";
  const signedIn = !path.startsWith("/auth/") && Boolean(await readAccessToken());
  // ⭐ lang 属性不是装饰：读屏软件靠它选发音，浏览器靠它选断行，样式靠它选中日字体。
  const locale = await getLocale();
  const theme = themeFromCookie((await cookies()).get(THEME_COOKIE)?.value);
  return (
    <html lang={locale} data-theme={theme} className={`${geist.variable} ${bricolage.variable} ${geistMono.variable}`}>
      <body className="min-h-screen overflow-x-clip">
        <NextIntlClientProvider>
          {signedIn ? (
            <AppFrame theme={theme} {...await loadFrame()}>{children}</AppFrame>
          ) : (
            // 未登录：背后垫一张应用外壳（只是画，inert），登录页作为弹窗叠在上面
            <div className="relative min-h-screen">
              <div className="fixed inset-0 overflow-hidden"><GuestShell /></div>
              <div className="fixed inset-0 bg-black/35 backdrop-blur-[1.5px]" />
              <main className="relative z-10 flex min-h-screen items-start justify-center px-4 py-10 md:items-center md:py-12">{children}</main>
            </div>
          )}
        </NextIntlClientProvider>
      </body>
    </html>
  );
}
