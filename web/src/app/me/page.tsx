import Link from "next/link";
import { unstable_rethrow } from "next/navigation";
import { ChevronRight, KeyRound, LogOut, Monitor, Settings, ShieldCheck } from "lucide-react";
import { getLocale, getTranslations } from "next-intl/server";
import { AccountSection } from "@/components/account/AccountSection";
import { getAccountAvailability, type AccountOptions } from "@/lib/accountOptions";
import { ApiError, getAccountOverview, getMyProfile, getSessions, listBanks, type AccountOverview, type Bank, type SessionInfo, type Tier } from "@/lib/api";
import { timeAgo } from "@/lib/format";
import { UserAvatar } from "@/components/UserAvatar";
import { Page, Section } from "@/components/Page";

export const revalidate = 0;

export async function generateMetadata() {
  return { title: (await getTranslations("me"))("title") };
}

/**
 * 我的（2026-10-09 用户裁定，P9 #31）：管「这个账号」—— 资料 · 档位 · 登录方式 · 能看的题库 · 登录设备 · 登出。
 * 「设置」只管「这个应用的偏好」（题库 / 语言 / 外观）。
 *
 * ⭐ 第三方账号的资料来自上游、每次登录同步，这里 ⛔ 不能改；用户名 + 密码的账号在「登录方式」那一段改名字、密码、邮箱。
 * ⭐ 登出只在这里（这一页唯一的实底按钮）—— 侧栏图标与设置页底部的登出已去掉，同一件事只留一个地方。
 * ⚠️ 登出只登出 Melete。再登录时能不能换一个账号，取决于上游的授权页给不给选。
 */
const NOTICE: Record<string, { key: string; tone: "ok" | "warn" }> = {
  "sess-ok": { key: "noticeSessOk", tone: "ok" },
  fail: { key: "noticeFail", tone: "warn" },
};

function TierPill({ tier, label }: { tier: Tier; label: string }) {
  const style =
    tier === "admin" ? "bg-ink text-raise" :
    tier === "advanced" ? "bg-accent-soft text-accent-ink" :
    "bg-line-2 text-muted";
  return <span className={`shrink-0 rounded-full px-2.5 py-0.5 text-[0.72rem] font-semibold ${style}`}>{label}</span>;
}

/** 「登录方式」那一段：off = 这个环境没开用户名 + 密码的账号，整段不出现，资料照旧注明来自第三方。 */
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

export default async function MePage({ searchParams }: { searchParams: Promise<{ n?: string; change?: string }> }) {
  const sp = await searchParams;
  const [t, account, locale, profile, banks, signIn] = await Promise.all([
    getTranslations("me"), getTranslations("account"), getLocale(), getMyProfile(), listBanks(), loadSignInMethod(),
  ]);
  const email = profile.email ?? (signIn.state === "on" ? signIn.account.email : undefined);
  const notice = sp.n ? NOTICE[sp.n] : undefined;

  // 登录设备：取不到不让整页 500（⛔ 先放行 Next 的内部信号，否则 401 时的续期会被吞掉）
  let sessions: SessionInfo[] = [];
  let sessionsFailed = false;
  try {
    sessions = await getSessions();
  } catch (e) {
    unstable_rethrow(e);
    sessionsFailed = true;
  }

  return (
    <Page title={t("title")}>
      {notice && (
        <div className="mb-6 rounded-md border px-4 py-3 text-sm"
             style={{
               borderColor: `var(--color-${notice.tone})`,
               background: `color-mix(in oklab, var(--color-${notice.tone}) 8%, transparent)`,
             }}>
          {t(notice.key)}
        </div>
      )}

      {/* 资料：只看，要改的在下面「登录方式」 */}
      <section className="flex items-center gap-4 px-4 pt-1">
        <UserAvatar name={profile.displayName} url={profile.avatarUrl} size={56} />
        <div className="min-w-0 flex-1">
          <p className="flex items-center gap-2">
            <span className="truncate text-[1.1rem] font-semibold">{profile.displayName}</span>
            <TierPill tier={profile.tier} label={t(`tier_${profile.tier}`)} />
          </p>
          {email && <p className="truncate text-[0.82rem] text-muted">{email}</p>}
          <p className="text-[0.74rem] text-muted">
            {t("joined", { when: timeAgo(profile.createdAt, locale) })}
            {" · "}
            {profile.lastLoginAt ? t("lastLogin", { when: timeAgo(profile.lastLoginAt, locale) }) : t("neverLogin")}
          </p>
        </div>
      </section>
      {signIn.state === "off" ? (
        <p className="mx-4 mb-8 mt-4 border-t border-line-2 pt-3 text-[0.74rem] text-muted">{t("profileNote")}</p>
      ) : (
        <div className="my-8">
          {signIn.state === "on" ? (
            <AccountSection account={signIn.account} options={signIn.options} thirdPartyEmail={profile.email}
                            initialPanel={sp.change === "password" ? "password" : undefined} />
          ) : (
            <Section icon={<KeyRound size={15} />} title={account("mine.title")}>
              <p className="px-4 pt-3 text-sm text-muted">{account("mine.unavailable")}</p>
            </Section>
          )}
        </div>
      )}

      {/* 我的题库：只列看得到的。⛔ 不写「普通账号只能看公开题库」之类的话 —— 那等于告诉他还有看不到的题库（2026-10-09 用户） */}
      <Section title={t("banksTitle")}>
        <ul>
          {banks.map((b: Bank) => (
            <li key={b.slug} className="mx-2 flex min-h-12 items-center gap-2 border-b border-line-2 py-2 pl-3 pr-1 text-[0.92rem]">
              <span className="min-w-0 flex-1 truncate">{b.name}</span>
              {b.visibility === "private" && (
                <span className="shrink-0 rounded-full border border-line px-2 py-0.5 text-[0.68rem] text-muted">{t("private")}</span>
              )}
            </li>
          ))}
        </ul>
      </Section>

      {/* 登录设备（原在设置页） */}
      <Section icon={<Monitor size={15} />} title={t("devTitle")}
               side={sessionsFailed ? undefined : t("devCount", { n: sessions.length })}>
        {sessionsFailed ? (
          <p className="px-4 pt-3 text-sm text-muted">{t("devFailed")}</p>
        ) : (
          <ul className="text-[0.88rem]">
            {sessions.map((s) => (
              <li key={s.id} className="mx-2 flex min-h-12 items-center gap-3 border-b border-line-2 py-2 pl-3 pr-1">
                <span className={`min-w-0 truncate ${s.current ? "font-medium text-ink" : "text-muted"}`}>
                  {s.deviceInfo?.slice(0, 60) || t("devUnknown")}
                </span>
                {s.current && (
                  <span className="shrink-0 rounded-sm border border-line px-1.5 text-[0.68rem] text-muted">{t("devCurrent")}</span>
                )}
                <time className="ml-auto shrink-0 text-[0.74rem] text-muted tabular-nums">{timeAgo(s.lastActiveAt, locale)}</time>
              </li>
            ))}
          </ul>
        )}
        <div className="px-4 pt-4">
          {sessions.length > 1 && (
            <form method="POST" action="/me/sessions" className="mb-3">
              <button type="submit" className="rounded-lg border px-4 py-2 text-[0.82rem] font-semibold"
                      style={{ borderColor: "var(--color-warn)", color: "var(--color-warn)" }}>
                {t("devLogoutOthers")}
              </button>
            </form>
          )}
          <p className="text-[0.74rem] text-muted">{t("devNote")}</p>
        </div>
      </Section>

      {/* 去别处：用户管理（只有 admin）· 设置 —— 电脑与手机都只从这里进（P9 #34），侧栏 / 底栏不单列。
          ⭐ 这两行是「去别的页」，留着箭头；入口列表（#42）去掉的是「选一组题」那种行上的箭头 */}
      <nav className="mx-2 mt-8 border-t border-line-2">
        {profile.tier === "admin" && (
          <Link href="/admin" className="flex min-h-12 items-center gap-3 border-b border-line-2 pl-3 pr-2 hover:bg-accent-soft">
            <ShieldCheck size={16} className="text-muted" />
            <span className="flex-1 text-[0.92rem]">{t("admin")}</span>
            <ChevronRight size={15} className="text-muted" />
          </Link>
        )}
        <Link href="/settings" className="flex min-h-12 items-center gap-3 border-b border-line-2 pl-3 pr-2 hover:bg-accent-soft">
          <Settings size={16} className="text-muted" />
          <span className="flex-1 text-[0.92rem]">{t("settings")}</span>
          <ChevronRight size={15} className="text-muted" />
        </Link>
      </nav>

      {/* 登出：这一页唯一的实底按钮 */}
      <a href="/auth/logout"
         className="mt-8 flex items-center justify-center gap-2 rounded-lg py-3 text-[0.92rem] font-semibold transition-opacity hover:opacity-90"
         style={{ background: "var(--color-cta)", color: "var(--color-cta-fg)" }}>
        <LogOut size={16} />{t("logout")}
      </a>
    </Page>
  );
}
