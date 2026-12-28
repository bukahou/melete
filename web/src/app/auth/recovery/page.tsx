import type { Metadata } from "next";
import { getTranslations } from "next-intl/server";
import { AuthPageGate } from "@/components/account/AuthPageGate";
import { RecoveryFlow } from "@/components/account/RecoveryFlow";
import { safeReturnPath } from "@/lib/session";

export async function generateMetadata(): Promise<Metadata> {
  return { title: (await getTranslations("account"))("recovery.title"), robots: { index: false, follow: false } };
}

/**
 * 找回密码；信里的按钮也到这一页（#token=…）。⚠️ 地址写在接口的信里（backend internal/letters），改它要两边一起改。
 * 登录着的人也打得开：可能是替别的账号找回，做完就换成那个账号的登录。
 */
export default async function RecoveryPage({ searchParams }: { searchParams: Promise<{ return?: string }> }) {
  const returnTo = safeReturnPath((await searchParams).return);
  return (
    <AuthPageGate returnTo={returnTo} needs={{ mail: true }} needsScript>
      {(options) => <RecoveryFlow options={options} returnTo={returnTo} />}
    </AuthPageGate>
  );
}
