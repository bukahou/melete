import type { Metadata } from "next";
import { getTranslations } from "next-intl/server";
import { AuthPageGate } from "@/components/account/AuthPageGate";
import { FreshOnReturn } from "@/components/account/FreshOnReturn";
import { RegisterFlow } from "@/components/account/RegisterFlow";
import { safeReturnPath } from "@/lib/session";

export async function generateMetadata(): Promise<Metadata> {
  return { title: (await getTranslations("account"))("register.title") };
}

/** 注册。登录着的人到不了这一页（proxy 直接送走）；刚在这一页注册好的不受影响，页面还停在这里说话。 */
export default async function RegisterPage({ searchParams }: { searchParams: Promise<{ return?: string }> }) {
  const returnTo = safeReturnPath((await searchParams).return);
  return (
    <AuthPageGate returnTo={returnTo} needs={{ registration: true, mail: true }} needsScript>
      {(options) => (
        <>
          <RegisterFlow options={options} returnTo={returnTo} />
          <FreshOnReturn />
        </>
      )}
    </AuthPageGate>
  );
}
