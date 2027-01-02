import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { getLocale, getTranslations } from "next-intl/server";
import { ConfirmFailed } from "@/components/admin/ConfirmFailed";
import { SignInMethod, contactOf } from "@/components/admin/SignInMethod";
import { UserSecurity } from "@/components/admin/UserSecurity";
import { UserHead } from "@/components/UserHead";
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
    <>
      <UserHead back={{ href: "/admin", label: t("title") }} user={user} tierLabel={t(`tier_${user.tier}`)}>
        {contact && <>{contact} · </>}<SignInMethod user={user} full />
        {" · "}{t("user.devices", { n: detail.activeSessions })}
        {" · "}{user.lastLoginAt ? t("lastLogin", { when: timeAgo(user.lastLoginAt, locale) }) : t("neverLogin")}
        {user.signInMethod === "password" && user.email && !user.emailVerified && <span className="block text-caution">{t("user.unverified")}</span>}
      </UserHead>
      <ConfirmFailed reason={confirm} />
      <UserSecurity detail={detail} me={await getAccountOverview()} options={availability.options} />
    </>
  );
}
