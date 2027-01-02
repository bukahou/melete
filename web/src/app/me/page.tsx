import Link from "next/link";
import { cookies } from "next/headers";
import { unstable_rethrow } from "next/navigation";
import { LogOut } from "lucide-react";
import { getLocale, getTranslations } from "next-intl/server";
import { AccountSection } from "@/components/account/AccountSection";
import { Notice } from "@/components/account/Notice";
import { ThemeSwitch } from "@/components/frame/ThemeSwitch";
import { LanguageChoice } from "@/components/LanguageChoice";
import { SettingGroup, SettingRow } from "@/components/SettingList";
import { UserHead } from "@/components/UserHead";
import type { Locale } from "@/i18n/locales";
import { getAccountAvailability, type AccountOptions } from "@/lib/accountOptions";
import { ApiError, getAccountOverview, getMyBank, getMyProfile, getSessions, listBanks, type AccountOverview } from "@/lib/api";
import { timeAgo } from "@/lib/format";
import { THEME_COOKIE, themeFromCookie } from "@/lib/theme";

export const revalidate = 0;

export async function generateMetadata() {
  return { title: (await getTranslations("me"))("title") };
}

/** 地址里的码 → 说哪一句。⛔ 不显示地址里带来的任何文字。 */
const NOTICE = { "sess-ok": { key: "noticeSessOk", tone: "done" }, fail: { key: "noticeFail", tone: "problem" } } as const;

/** 「登录方式」那一段：off = 这个环境没开邮箱 + 密码的账号，只注明资料来自第三方。 */
type SignInMethod = { state: "on"; account: AccountOverview; options: AccountOptions } | { state: "off" | "failed" };

async function loadSignInMethod(): Promise<SignInMethod> {
  const [account, availability] = await Promise.all([
    getAccountOverview().catch((e) => {
      unstable_rethrow(e); // ⛔ 先放行 Next 的内部信号，否则 401 时的续期会被吞掉
      if (e instanceof ApiError && e.status === 404) return null;
      return "failed" as const;
    }),
    getAccountAvailability(),
  ]);
  if (account === null) return { state: "off" };
  return account === "failed" || availability.state !== "on" ? { state: "failed" } : { state: "on", account, options: availability.options };
}

/** 取不到就少这一段，⛔ 不让整页打不开。 */
const optional = <T,>(loading: Promise<T>): Promise<T | null> => loading.catch((e) => { unstable_rethrow(e); return null; });

/**
 * 我的：这个账号（头像与名字、登录方式、登录设备、登出）与这个应用的偏好（题库、外观、语言）都在这一页。
 *
 * 第三方账号的资料来自上游、每次登录同步，这里 ⛔ 不能改；邮箱 + 密码的账号在「登录方式」那一段改名字、密码、邮箱。
 * 会让人退出登录的排在最后，都只是描边。手机底栏放不下用语集与书签，入口在这一页最上面。
 * #bank 是别处「换题库」指过来的地方，⚠️ 改它要连 next.config.ts 的旧地址一起看。
 * ⚠️ 登出只登出 Melete。再登录时能不能换一个账号，取决于上游的授权页给不给选。
 */
export default async function MePage({ searchParams }: { searchParams: Promise<{ n?: string; change?: string }> }) {
  const sp = await searchParams;
  const [t, nav, account, locale, profile, signIn, banks, chosen, sessions, jar] = await Promise.all([
    getTranslations("me"), getTranslations("nav"), getTranslations("account"), getLocale(), getMyProfile(), loadSignInMethod(),
    optional(listBanks()), optional(getMyBank()), optional(getSessions()), cookies(),
  ]);
  const email = profile.email ?? (signIn.state === "on" ? signIn.account.email : undefined);
  const notice = sp.n && Object.hasOwn(NOTICE, sp.n) ? NOTICE[sp.n as keyof typeof NOTICE] : undefined;
  const recent = chosen?.source === "recent" ? banks?.find((b) => b.slug === chosen.bankSlug)?.name ?? chosen.bankSlug : undefined;

  return (
    <>
      <UserHead user={profile} tierLabel={t(`tier_${profile.tier}`)}>
        {email && <>{email} · </>}{t("joined", { when: timeAgo(profile.createdAt, locale) })}
        {" · "}{profile.lastLoginAt ? t("lastLogin", { when: timeAgo(profile.lastLoginAt, locale) }) : t("neverLogin")}
      </UserHead>

      <div className="setting-list">
        {notice && <Notice tone={notice.tone} title={t(notice.key)} />}

        <nav className="pills md:hidden" aria-label={t("shelf")}>
          <Link href="/bookmarks" className="pill">{nav("bookmarks")}</Link>
          <Link href="/glossary" className="pill">{nav("glossary")}</Link>
        </nav>

        {signIn.state === "on" ? (
          <AccountSection account={signIn.account} options={signIn.options} thirdPartyEmail={profile.email}
                          initialPanel={sp.change === "password" ? "password" : undefined} />
        ) : (
          <SettingGroup id="account" title={account("mine.title")}>
            <p className="setting-note">{signIn.state === "off" ? t("profileNote") : account("mine.unavailable")}</p>
          </SettingGroup>
        )}

        {/* 只列看得到的。⛔ 不写「普通账号只能看公开题库」之类的话 —— 那等于告诉他还有看不到的题库 */}
        <SettingGroup id="bank" title={t("banksTitle")}>
          {!banks?.length ? <p className="setting-note">{t(banks ? "bankNone" : "bankFailed")}</p> : (
            <ul>
              {banks.map((b) => (
                <SettingRow key={b.slug} value={<span id={`bank-${b.slug}`}>{b.name}{b.visibility === "private" && <> <span className="tag">{t("private")}</span></>}</span>}>
                  {chosen?.source === "chosen" && chosen.bankSlug === b.slug ? <span className="text-[0.875rem] text-muted">{t("bankCurrent")}</span> : (
                    <form method="POST" action="/settings/bank">
                      <input type="hidden" name="bank" value={b.slug} />
                      <button type="submit" id={`use-${b.slug}`} aria-labelledby={`use-${b.slug} bank-${b.slug}`} className="btn-quiet btn-small">{t("bankUse")}</button>
                    </form>
                  )}
                </SettingRow>
              ))}
            </ul>
          )}
          {!!banks?.length && <p className="setting-note">{recent && <>{t("bankRecentNote", { name: recent })} </>}{t("bankNote")}</p>}
        </SettingGroup>

        <SettingGroup id="look" title={t("lookTitle")}>
          <ul>
            <SettingRow label={t("themeTitle")} value={<ThemeSwitch theme={themeFromCookie(jar.get(THEME_COOKIE)?.value)} named />} />
            <SettingRow label={t("language")} value={<LanguageChoice current={locale as Locale} returnTo="/me" label={t("language")} />} note={t("langNote")} />
          </ul>
        </SettingGroup>

        {profile.tier === "admin" && (
          <SettingGroup id="admin" title={t("manage")}>
            <ul><SettingRow value={t("admin")} note={t("adminNote")}><Link href="/admin" className="btn-quiet btn-small">{t("open")}</Link></SettingRow></ul>
          </SettingGroup>
        )}

        <SettingGroup id="devices" title={t("devTitle")} side={sessions && t("devCount", { n: sessions.length })}>
          {sessions === null ? <p className="setting-note">{t("devFailed")}</p> : (
            <ul>
              {sessions.map((s) => (
                <SettingRow key={s.id} value={<>{s.deviceInfo?.slice(0, 60) || t("devUnknown")}{s.current && <> <span className="tag">{t("devCurrent")}</span></>}</>}>
                  <time className="num shrink-0 text-[0.8125rem] text-muted" dateTime={s.lastActiveAt}>{timeAgo(s.lastActiveAt, locale)}</time>
                </SettingRow>
              ))}
            </ul>
          )}
          <p className="setting-note">{t("devNote")}</p>
          <div className="mt-5 flex flex-wrap gap-2.5">
            {sessions !== null && sessions.length > 1 && (
              <form method="POST" action="/me/sessions"><button type="submit" className="btn-quiet btn-small">{t("devLogoutOthers")}</button></form>
            )}
            {/* ⛔ 不用 <Link>：一出现就会预取，而这个地址一访问就登出 */}
            <a href="/auth/logout" className="btn-quiet btn-small"><LogOut size={15} aria-hidden />{t("logout")}</a>
          </div>
        </SettingGroup>
        {/* 版本号 = 镜像的标签：打开页面就知道跑的是哪一版 */}
        <p className="num pt-2 text-[0.8125rem] text-muted">{process.env.APP_VERSION ?? "dev"}</p>
      </div>
    </>
  );
}
