import Link from "next/link";
import { notFound } from "next/navigation";
import { ChevronLeft, ChevronRight } from "lucide-react";
import { getLocale, getTranslations } from "next-intl/server";
import { unstable_rethrow } from "next/navigation";
import { getAccountAvailability, type AccountOptions } from "@/lib/accountOptions";
import { ApiError, getAccountOverview, getLockouts, listAdminUsers, type AdminUser, type AdminUserPage } from "@/lib/api";
import { timeAgo } from "@/lib/format";
import { Notice } from "@/components/account/Notice";
import { ConfirmFailed } from "@/components/admin/ConfirmFailed";
import { LockoutList } from "@/components/admin/LockoutList";
import { MailReportSection } from "@/components/admin/MailReportSection";
import { SignInMethod, contactOf } from "@/components/admin/SignInMethod";
import { TierPill } from "@/components/admin/TierPill";
import { UserAvatar } from "@/components/UserAvatar";
import { Section } from "@/components/Page";
import { SceneHead } from "@/components/SceneHead";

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
const NOTICE = {
  ok: { key: "noticeOk", tone: "done" },
  admin: { key: "noticeAdmin", tone: "problem" },
  fail: { key: "noticeFail", tone: "problem" },
} as const;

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
  const notice = sp.n && Object.hasOwn(NOTICE, sp.n) ? NOTICE[sp.n as keyof typeof NOTICE] : undefined;
  const pages = Math.max(1, Math.ceil(data.total / data.pageSize));
  return (
    <>
      <SceneHead back={{ href: "/me", label: t("mine") }} title={t("title")} count={t("total", { n: data.total })}>
        {accounts && <div className="mt-4"><Link href="/admin/users/new" className="btn">{t("create.open")}</Link></div>}
      </SceneHead>
      <div className="mt-6 grid max-w-[40rem] gap-3 empty:hidden">
        {notice && <Notice tone={notice.tone} title={t(notice.key)} />}
      </div>
      <ConfirmFailed reason={sp.confirm} />

      {accounts && <Locked options={accounts} />}
      <Section title={t("users")}>
        <ul className="user-list">
          {data.items.map((u) => <UserRow key={u.id} user={u} page={page} withAccounts={accounts !== null} locale={locale} />)}
        </ul>
        {pages > 1 && (
          <div className="mt-5 flex items-center justify-center gap-5">
            {page > 1 && <Link href={`/admin?page=${page - 1}`} className="btn-quiet btn-small"><ChevronLeft size={15} aria-hidden />{t("prev")}</Link>}
            <span className="num text-[0.875rem] text-muted">{page} / {pages}</span>
            {page < pages && <Link href={`/admin?page=${page + 1}`} className="btn-quiet btn-small">{t("next")}<ChevronRight size={15} aria-hidden /></Link>}
          </div>
        )}
        {/* 管理的人要知道「升级」到底意味着什么 */}
        <dl className="tier-notes">
          {(["basic", "advanced", "admin"] as const).map((tier) => (
            <div key={tier}><dt><TierPill tier={tier} label={t(`tier_${tier}`)} /></dt><dd>{t(`tierNote_${tier}`)}</dd></div>
          ))}
        </dl>
      </Section>
      {accounts && <MailReportSection />}
    </>
  );
}

/** 一个人：电脑上是一行，手机上是一张卡。withAccounts：开着邮箱 + 密码的账号，能点开、看得到用什么登录。 */
async function UserRow({ user: u, page, withAccounts, locale }: { user: AdminUser; page: number; withAccounts: boolean; locale: string }) {
  const t = await getTranslations("admin");
  const contact = withAccounts ? contactOf(u) : u.email;
  return (
    <li className="user-row">
      <UserAvatar name={u.displayName} url={u.avatarUrl} size={40} />
      <span className="user-name">
        {withAccounts ? <Link href={`/admin/users/${u.id}`} id={`user-${u.id}`}>{u.displayName}</Link> : <strong id={`user-${u.id}`}>{u.displayName}</strong>}
        {contact && <small>{contact}</small>}
      </span>
      <span className="user-facts">
        {withAccounts && <span><SignInMethod user={u} /></span>}
        <small>{t("joined", { when: timeAgo(u.createdAt, locale) })}{" · "}{u.lastLoginAt ? t("lastLogin", { when: timeAgo(u.lastLoginAt, locale) }) : t("neverLogin")}</small>
      </span>
      <TierPill tier={u.tier} label={t(`tier_${u.tier}`)} />
      {u.tier !== "admin" && (
        <form method="POST" action="/admin/tier">
          <input type="hidden" name="userId" value={u.id} />
          <input type="hidden" name="tier" value={u.tier === "basic" ? "advanced" : "basic"} />
          <input type="hidden" name="page" value={page} />
          <button type="submit" id={`tier-${u.id}`} aria-labelledby={`tier-${u.id} user-${u.id}`} className="btn-quiet btn-small">{u.tier === "basic" ? t("upgrade") : t("downgrade")}</button>
        </form>
      )}
    </li>
  );
}
