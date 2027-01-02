import type { Metadata } from "next";
import { KeyRound } from "lucide-react";
import { getTranslations } from "next-intl/server";
import { AuthCard } from "@/components/account/AuthCard";
import { ButtonLink } from "@/components/account/buttons";
import { FreshOnReturn } from "@/components/account/FreshOnReturn";
import { GoogleMark } from "@/components/account/GoogleMark";
import { Notice } from "@/components/account/Notice";
import { PasswordSignInForm } from "@/components/account/PasswordSignInForm";
import { failureFromQuery } from "@/lib/accountFailure";
import { getAccountAvailability } from "@/lib/accountOptions";
import { loginErrorKey } from "@/lib/loginError";
import { safeReturnPath } from "@/lib/session";

export async function generateMetadata(): Promise<Metadata> {
  return { title: (await getTranslations("login"))("title") };
}

/**
 * 登录。Google 在上面，邮箱 + 密码在下面。
 *
 * ⭐ 按钮写明会去哪一家（Google）：点之前就该知道会被带去哪。⚠️ 加了别的上游，这里的字要跟着改。
 *   ⛔ 界面上不写登录中转的内部名字，用户不认识。
 * ⭐ Google 是这一页唯一的实底按钮。
 * ⭐ 有没有「用邮箱」以接口为准。没开时只有 Google；问不到时 Google 照样能用，另说一句邮箱登录暂时用不了。
 * 登录着的人到不了这一页（proxy 直接送走）。
 */
export default async function LoginPage({ searchParams }: {
  searchParams: Promise<{ oidc_error?: string; return?: string; error?: string; wait?: string }>;
}) {
  const sp = await searchParams;
  const t = await getTranslations("login");
  const returnTo = safeReturnPath(sp.return);
  const account = await getAccountAvailability();
  const withPassword = account.state === "on";

  return (
    <AuthCard title={t("title")} sub={t("sub")}>
      {sp.oidc_error && <Notice tone="problem" title={t(loginErrorKey(sp.oidc_error))} />}
      <div className="grid gap-2.5">
        {/* hard：这个地址一访问就开始一次第三方登录、占一次频率额度，还会跳到别的网站 */}
        <ButtonLink hard href={`/auth/akasha?return=${encodeURIComponent(returnTo)}`}>
          {account.state === "off" ? <KeyRound size={16} aria-hidden /> : <GoogleMark />}{t("thirdParty")}
        </ButtonLink>
        <p className="text-center text-[0.8125rem] text-muted">{t("autoRegister")}</p>
      </div>
      {account.state !== "off" && <div className="gate-or">{t("orEmail")}</div>}
      {withPassword && (
        <PasswordSignInForm returnTo={returnTo} failure={failureFromQuery(sp.error, sp.wait)} registrationOpen={account.options.registrationOpen} />
      )}
      {account.state === "unknown" && <p className="text-[0.875rem] text-mid">{t("emailUnavailable")}</p>}
      <p className="mt-2 text-[0.8125rem] leading-relaxed text-muted">{t("copyright")}</p>
      <FreshOnReturn />
    </AuthCard>
  );
}
