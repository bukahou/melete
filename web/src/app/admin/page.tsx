import Link from "next/link";
import { notFound } from "next/navigation";
import { ChevronLeft, ChevronRight } from "lucide-react";
import { getLocale, getTranslations } from "next-intl/server";
import { unstable_rethrow } from "next/navigation";
import { getAccountAvailability, type AccountOptions } from "@/lib/accountOptions";
import { ApiError, getAccountOverview, getLockouts, listAdminUsers, type AdminUser, type AdminUserPage } from "@/lib/api";
import { timeAgo } from "@/lib/format";
import { ButtonLink } from "@/components/account/buttons";
import { ConfirmFailed } from "@/components/admin/ConfirmFailed";
import { LockoutList } from "@/components/admin/LockoutList";
import { MailReportSection } from "@/components/admin/MailReportSection";
import { SignInMethod, contactOf } from "@/components/admin/SignInMethod";
import { TierPill } from "@/components/admin/TierPill";
import { UserAvatar } from "@/components/UserAvatar";
import { Page, Section } from "@/components/Page";

export const revalidate = 0;

/**
 * 用户管理。
 *
 * 三档：普通（公开题库）· 高级（全部题库）· admin（全部 + 管理普通 / 高级）。
 * admin 在这里把普通用户升级为高级、把高级降回普通。
 *   ⛔ admin 不能操作任何 admin（含自己）—— 那一行没有按钮，后端也拒绝。
 *   ⛔ 这里没有「设为 admin」—— 由超级用户（= 直接操作数据库的人）决定。
 * 开着邮箱 + 密码的账号时另有：各用什么登录、新建账号、点开一个人（重置密码）、谁被锁着、寄信好不好；没开时这一页和原来一样。
 * ⚠️ 非 admin 打开这一页：接口回 404 ⇒ 这里也是 404。侧栏不显示入口只是方便，门在后端。
 */
const NOTICE: Record<string, { key: string; tone: "ok" | "warn" }> = {
  ok: { key: "noticeOk", tone: "ok" },
  admin: { key: "noticeAdmin", tone: "warn" },
  fail: { key: "noticeFail", tone: "warn" },
};

/** 锁定那一段；取不到时整段不出现，⛔ 不让整页打不开。 */
async function Locked({ options }: { options: AccountOptions }) {
  try {
    const [lockouts, me] = await Promise.all([getLockouts(), getAccountOverview()]);
    return <LockoutList lockouts={lockouts} me={me} options={options} />;
  } catch (e) {
    unstable_rethrow(e);
    console.error("[admin] 锁定的情况取不到", e);
    return null;
  }
}

export default async function AdminPage({ searchParams }: { searchParams: Promise<{ page?: string; n?: string; confirm?: string }> }) {
  const sp = await searchParams;
  const page = Math.max(1, Number(sp.page) || 1);
  const [t, locale, availability] = await Promise.all([getTranslations("admin"), getLocale(), getAccountAvailability()]);
  const accounts = availability.state === "on" ? availability.options : null;
  let data: AdminUserPage;
  try {
    data = await listAdminUsers(page);
  } catch (e) {
    if (e instanceof ApiError && e.status === 404) notFound();
    throw e;
  }
  const notice = sp.n ? NOTICE[sp.n] : undefined;
  const pages = Math.max(1, Math.ceil(data.total / data.pageSize));
  const action = (u: AdminUser) =>
    u.tier === "admin" ? null : (
      <form method="POST" action="/admin/tier" className="shrink-0">
        <input type="hidden" name="userId" value={u.id} />
        <input type="hidden" name="tier" value={u.tier === "basic" ? "advanced" : "basic"} />
        <input type="hidden" name="page" value={page} />
        <button type="submit"
                className="rounded-lg px-3 py-1.5 text-[0.8rem] font-semibold"
                style={u.tier === "basic"
                  ? { background: "var(--color-sel)", color: "var(--color-accent-ink)" }
                  : { border: "1px solid var(--color-line)", color: "var(--color-muted)" }}>
          {u.tier === "basic" ? t("upgrade") : t("downgrade")}
        </button>
      </form>
    );

  return (
    <Page title={t("title")} crumbs={[{ href: "/me", label: t("mine") }, { label: t("title") }]}
          actions={accounts && <ButtonLink href="/admin/users/new" kind="outline" size="small">{t("create.open")}</ButtonLink>}>
      <ConfirmFailed reason={sp.confirm} />
      {/* 三档说明：管理的人要知道「升级」到底意味着什么 */}
      <section className="grid gap-2 px-4 text-[0.84rem]">
        {(["basic", "advanced", "admin"] as const).map((tier) => (
          <p key={tier} className="flex items-baseline gap-3">
            <TierPill tier={tier} label={t(`tier_${tier}`)} />
            <span className="text-muted">{t(`tierNote_${tier}`)}</span>
          </p>
        ))}
      </section>

      {notice && (
        <div className="mt-6 rounded-md border px-4 py-3 text-sm"
             style={{
               borderColor: `var(--color-${notice.tone})`,
               background: `color-mix(in oklab, var(--color-${notice.tone}) 8%, transparent)`,
             }}>
          {t(notice.key)}
        </div>
      )}

      <div className="mt-8">
        {accounts && <Locked options={accounts} />}
        <Section title={t("users")} side={t("total", { n: data.total })}>
          {data.items.map((u) => (
            <div key={u.id} className="mx-2 flex min-h-14 items-center gap-3 border-b border-line-2 py-2.5 pl-3 pr-1">
              <UserAvatar name={u.displayName} url={u.avatarUrl} />
              <span className="min-w-0 flex-1">
                {accounts ? <Link href={`/admin/users/${u.id}`} className="block truncate text-[0.92rem] hover:underline">{u.displayName}</Link>
                  : <span className="block truncate text-[0.92rem]">{u.displayName}</span>}
                {accounts ? contactOf(u) && <span className="block text-[0.72rem] leading-snug text-muted [overflow-wrap:anywhere] sm:truncate">{contactOf(u)}</span>
                  : u.email && <span className="block truncate text-[0.72rem] text-muted">{u.email}</span>}
                <span className="block truncate text-[0.7rem] text-muted">
                  {t("joined", { when: timeAgo(u.createdAt, locale) })}
                  {" · "}
                  {u.lastLoginAt ? t("lastLogin", { when: timeAgo(u.lastLoginAt, locale) }) : t("neverLogin")}
                </span>
                {accounts && <span className="mt-0.5 block text-[0.76rem] sm:hidden"><SignInMethod user={u} full /></span>}
              </span>
              {accounts && <span className="hidden w-[5.5rem] shrink-0 text-[0.82rem] sm:block"><SignInMethod user={u} /></span>}
              {/* 固定宽度：档位的字长短不同，不然前面那一列会参差 */}
              <span className={accounts ? "w-[3.6rem] shrink-0 text-right" : "contents"}><TierPill tier={u.tier} label={t(`tier_${u.tier}`)} /></span>
              <span className={`${accounts ? "sm:w-[6.5rem]" : "w-[6.5rem]"} shrink-0 text-right`}>{action(u)}</span>
            </div>
          ))}
          {pages > 1 && (
            <div className="mx-2 flex items-center justify-between px-3 py-3 text-[0.82rem]">
              {page > 1 ? <Link href={`/admin?page=${page - 1}`} className="inline-flex items-center gap-1 text-mid hover:text-ink"><ChevronLeft size={14} />{t("prev")}</Link> : <span />}
              <span className="text-muted tabular-nums">{page} / {pages}</span>
              {page < pages ? <Link href={`/admin?page=${page + 1}`} className="inline-flex items-center gap-1 text-mid hover:text-ink">{t("next")}<ChevronRight size={14} /></Link> : <span />}
            </div>
          )}
        </Section>
        {accounts && <MailReportSection />}
      </div>
    </Page>
  );
}
