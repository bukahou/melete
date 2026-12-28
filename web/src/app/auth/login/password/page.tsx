import type { Metadata } from "next";
import { getTranslations } from "next-intl/server";
import { AuthCard } from "@/components/account/AuthCard";
import { AuthPageGate } from "@/components/account/AuthPageGate";
import { FreshOnReturn } from "@/components/account/FreshOnReturn";
import { PasswordSignInForm } from "@/components/account/PasswordSignInForm";
import { failureFromQuery } from "@/lib/accountFailure";
import { authPages } from "@/lib/authPages";
import { safeReturnPath } from "@/lib/session";

export async function generateMetadata(): Promise<Metadata> {
  return { title: (await getTranslations("account"))("signInTitle") };
}

/** 用密码登录。登录着的人到不了这一页（proxy 直接送走）；这个环境没开密码登录时是 404。 */
export default async function PasswordSignInPage({ searchParams }: { searchParams: Promise<{ error?: string; wait?: string; return?: string }> }) {
  const sp = await searchParams;
  const t = await getTranslations("account");
  const returnTo = safeReturnPath(sp.return);
  return (
    <AuthPageGate returnTo={returnTo}>
      {(options) => (
        <AuthCard title={t("signInTitle")} back={{ href: authPages.chooser(returnTo), label: t("otherWays") }}>
          <PasswordSignInForm returnTo={returnTo} failure={failureFromQuery(sp.error, sp.wait)} registrationOpen={options.registrationOpen} />
          <FreshOnReturn />
        </AuthCard>
      )}
    </AuthPageGate>
  );
}
