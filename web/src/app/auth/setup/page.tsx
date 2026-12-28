import type { Metadata } from "next";
import { getTranslations } from "next-intl/server";
import { AuthPageGate } from "@/components/account/AuthPageGate";
import { SetupForm } from "@/components/account/SetupForm";

export async function generateMetadata(): Promise<Metadata> {
  return { title: (await getTranslations("account"))("setup.title"), robots: { index: false, follow: false } };
}

/** 凭管理员给的设定码设密码。⚠️ 地址写在接口的信里（backend internal/letters），改它要两边一起改。登录着的人也打得开。 */
export default function SetupPage() {
  return (
    <AuthPageGate returnTo="/" needsScript>
      {(options) => <SetupForm options={options} />}
    </AuthPageGate>
  );
}
