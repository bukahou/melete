import { notFound } from "next/navigation";
import { getTranslations } from "next-intl/server";
import { getAccountAvailability, type AccountOptions } from "@/lib/accountOptions";
import { authPages } from "@/lib/authPages";
import { AuthCard } from "./AuthCard";
import { ButtonLink } from "./buttons";

/** 这一页要用到什么：注册要开放着、也要发得出信；找回要发得出信。 */
type Needs = { registration?: boolean; mail?: boolean };

/**
 * 用密码登录、注册、找回、设定密码这几页共用的门：
 *   · 这个环境没开用户名 + 密码的账号 → 404；
 *   · 问不到接口、不开放注册、发不出信 → 说清楚是哪一种，⛔ 不给一张交了也没用的表单；
 *   · 都具备 → 按接口给的规则画（children）。
 */
export async function AuthPageGate({ returnTo, needs = {}, needsScript = false, children }: {
  returnTo: string;
  needs?: Needs;
  /** 没有脚本就用不了的页面 */
  needsScript?: boolean;
  children: (options: AccountOptions) => React.ReactNode;
}) {
  const account = await getAccountAvailability();
  if (account.state === "off") notFound();
  const t = await getTranslations("account");
  const why = account.state === "on" ? whyClosed(account.options, needs) : "unreachable";
  if (account.state !== "on" || why) {
    return (
      <AuthCard title={t(`closed.${why}.title`)}>
        <p className="text-[0.88rem] leading-relaxed">{t(`closed.${why}.body`)}</p>
        <ButtonLink href={authPages.chooser(returnTo)}>{t("goSignIn")}</ButtonLink>
      </AuthCard>
    );
  }
  return (
    <>
      {needsScript && <noscript><p className="fixed inset-x-0 top-0 z-20 bg-raise px-4 py-3 text-center text-sm">{t("needsScript")}</p></noscript>}
      {children(account.options)}
    </>
  );
}

/** 开着，但这一页现在用不了的原因（messages 的 account.closed 里的键）。 */
function whyClosed({ registrationOpen, mailAvailable }: AccountOptions, needs: Needs): string | null {
  if (needs.registration && !registrationOpen) return "registrationClosed";
  if (needs.mail && !mailAvailable) return needs.registration ? "noMailToRegister" : "noMailToRecover";
  return null;
}
