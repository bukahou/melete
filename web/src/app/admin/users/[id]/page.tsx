import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { getLocale, getTranslations } from "next-intl/server";
import { ConfirmFailed } from "@/components/admin/ConfirmFailed";
import { SignInMethod, contactOf } from "@/components/admin/SignInMethod";
import { TierPill } from "@/components/admin/TierPill";
import { UserSecurity } from "@/components/admin/UserSecurity";
import { Page } from "@/components/Page";
import { UserAvatar } from "@/components/UserAvatar";
import { getAccountAvailability } from "@/lib/accountOptions";
import { ApiError, getAccountOverview, getAdminUser } from "@/lib/api";
import { timeAgo } from "@/lib/format";

export const revalidate = 0;

export async function generateMetadata(): Promise<Metadata> {
  return { title: (await getTranslations("admin"))("title") };
}

/** 一个用户：怎么登录、锁没锁着、重置密码。不是 admin、没有这个人 ⇒ 接口回 404，这里也是 404。 */
export default async function AdminUserPage({ params, searchParams }: { params: Promise<{ id: string }>; searchParams: Promise<{ confirm?: string }> }) {
  const [{ id }, { confirm }, t, locale, availability] = await Promise.all([params, searchParams, getTranslations("admin"), getLocale(), getAccountAvailability()]);
  if (availability.state !== "on") notFound();
  const detail = await getAdminUser(id).catch((e) => {
    if (e instanceof ApiError && e.status === 404) notFound();
    throw e;
  });
  const { user } = detail;
  const contact = contactOf(user);
  return (
    <Page title={user.displayName} crumbs={[{ href: "/me", label: t("mine") }, { href: "/admin", label: t("title") }, { label: user.displayName }]}>
      <ConfirmFailed reason={confirm} />
      <section className="mb-8 flex items-center gap-4 px-4 pt-1">
        <UserAvatar name={user.displayName} url={user.avatarUrl} size={48} />
        <div className="min-w-0 flex-1">
          <p className="flex items-center gap-2">
            <span className="truncate text-[1.05rem] font-semibold">{user.displayName}</span>
            <TierPill tier={user.tier} label={t(`tier_${user.tier}`)} />
          </p>
          {contact && <p className="text-[0.82rem] text-muted [overflow-wrap:anywhere]">{contact}</p>}
          <p className="mt-0.5 flex flex-wrap items-center gap-x-1.5 text-[0.74rem] text-muted">
            <span className="inline-flex items-center gap-1.5"><SignInMethod user={user} full /> ·</span>
            <span>{t("user.devices", { n: detail.activeSessions })} · {user.lastLoginAt ? t("lastLogin", { when: timeAgo(user.lastLoginAt, locale) }) : t("neverLogin")}</span>
          </p>
          {user.signInMethod === "password" && user.email && !user.emailVerified && <p className="text-[0.74rem] text-caution">{t("user.unverified")}</p>}
        </div>
      </section>
      <UserSecurity detail={detail} me={await getAccountOverview()} options={availability.options} />
    </Page>
  );
}
