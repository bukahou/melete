import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { getTranslations } from "next-intl/server";
import { ConfirmFailed } from "@/components/admin/ConfirmFailed";
import { NewAccountForm } from "@/components/admin/NewAccountForm";
import { Page } from "@/components/Page";
import { getAccountAvailability } from "@/lib/accountOptions";
import { getAccountOverview, getMyAccess } from "@/lib/api";

export const revalidate = 0;

export async function generateMetadata(): Promise<Metadata> {
  return { title: (await getTranslations("admin"))("create.title") };
}

/** 新建账号。不是 admin、这个环境没开用户名 + 密码的账号 ⇒ 404；门在后端，这里只是不画一张交了也没用的表单。 */
export default async function NewAccountPage({ searchParams }: { searchParams: Promise<{ confirm?: string }> }) {
  const [{ confirm }, t, access, availability] = await Promise.all([searchParams, getTranslations("admin"), getMyAccess(), getAccountAvailability()]);
  if (access.tier !== "admin" || availability.state !== "on") notFound();
  return (
    <Page title={t("create.title")} crumbs={[{ href: "/me", label: t("mine") }, { href: "/admin", label: t("title") }, { label: t("create.title") }]}>
      <ConfirmFailed reason={confirm} />
      <NewAccountForm me={await getAccountOverview()} options={availability.options} askAtOnce={!confirm} />
    </Page>
  );
}
