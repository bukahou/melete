import { ChevronRight, Search } from "lucide-react";
import { getLocale, getTranslations } from "next-intl/server";
import { CardChevron, CardPair, CardTitle, DrillTiles, Figure, FigurePair, HOME_CARD, HomeFrame } from "@/components/home/HomeParts";
import { SideNav } from "@/components/SideNav";
import type { Locale } from "@/i18n/locales";

/**
 * 未登录时垫在登录弹窗背后的「应用外壳」（2026-10-08 用户裁定：参照 it-pass，⛔ 不再一上来就是一整页的墙）。
 *
 * 它只是一张画：真实的侧栏 + 首页骨架（卡片标题是真的，数字一律「—」），整块 inert + aria-hidden ——
 * 点不动、键盘进不去、读屏跳过。⛔ 不取任何数据：登录前不碰 API，也就不存在「没登录看到了什么」的问题。
 * ⚠️ 登录仍然是必须的（用户裁定）—— 这里改的只是「先看到这是什么，再登录」的观感。
 */
export async function GuestShell() {
  const [t, nav, locale] = await Promise.all([getTranslations("dash"), getTranslations(), getLocale()]);
  const dash = <span className="text-muted">—</span>;

  return (
    <div className="pointer-events-none flex min-h-screen select-none" aria-hidden inert>
      <SideNav
        locale={locale as Locale}
        version=""
        labels={{
          home: nav("nav.home"), history: nav("nav.history"), glossary: nav("nav.glossary"),
          bookmarks: nav("nav.bookmarks"), settings: nav("common.settings"),
          logout: nav("common.logout"), soon: nav("nav.soon"), admin: nav("nav.admin"), mine: nav("nav.mine"),
        }}
      />
      <main className="flex min-w-0 flex-1 flex-col">
        <HomeFrame>
          <div className="flex items-center gap-3 rounded-full border border-line bg-tile px-[1.1rem] py-3 text-muted">
            <Search size={16} /><span className="flex-1 text-[0.92rem]">{t("searchPlaceholder")}</span><ChevronRight size={14} />
          </div>
          <CardPair>
            <section className={`${HOME_CARD} flex flex-col`}>
              <CardTitle side={<CardChevron />}>{t("historyTitle")}</CardTitle>
              <FigurePair>
                <Figure label={t("guestRecent")} value={dash} />
                <Figure label={t("historyTotal")} value={dash} />
              </FigurePair>
            </section>
            <section className={HOME_CARD}>
              <CardTitle side={<CardChevron />}>{t("passTitle")}</CardTitle>
              <p className="text-[0.78rem] leading-normal text-muted">{t("estimateLabel")}</p>
              <p className="text-[2.5rem] font-semibold leading-tight text-muted">—</p>
              <div className="mt-2.5"><div className="ruler"><div className="ruler-track" /></div></div>
            </section>
          </CardPair>
          <section className={HOME_CARD}>
            <CardTitle>{t("drillTitle")}</CardTitle>
            <DrillTiles t={t} domain={t("guestDomain")} />
          </section>
        </HomeFrame>
      </main>
    </div>
  );
}
