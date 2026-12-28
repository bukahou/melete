"use client";

import { useState } from "react";
import { useTranslations } from "next-intl";
import type { PasswordSetResult } from "@/lib/accountClient";
import { authPages, CHANGE_PASSWORD_HREF } from "@/lib/authPages";
import { AuthCard } from "./AuthCard";
import { ButtonLink } from "./buttons";
import { Notice } from "./Notice";

/**
 * 设好密码之后：没有别的要说就直接去 returnTo；密码在别处泄露过、或这台没登录上，停下来说一句。
 * finish 返回 true = 就要离开这一页了。
 */
export function usePasswordDone(returnTo: string) {
  const [outcome, setOutcome] = useState<PasswordSetResult | null>(null);
  const finish = (result: PasswordSetResult): boolean => {
    if (!result.signedIn || result.passwordBreached) {
      setOutcome(result);
      return false;
    }
    // 整页打开：应用外壳按登录状态画。用 replace —— 后退不该再回到这张表单
    window.location.replace(returnTo);
    return true;
  };
  return { outcome, finish };
}

export function PasswordDone({ registered = false, outcome, returnTo }: { registered?: boolean; outcome: PasswordSetResult; returnTo: string }) {
  const t = useTranslations("account");
  return (
    <AuthCard title={t(registered ? "done.registered" : "done.passwordSet")}>
      {outcome.passwordBreached && <Notice tone="warn" title={t("done.breached")}>{t("done.breachedDetail")}</Notice>}
      {outcome.signedIn ? (
        <>
          <ButtonLink href={CHANGE_PASSWORD_HREF} hard>{t("done.changeNow")}</ButtonLink>
          <ButtonLink href={returnTo} kind="outline" hard>{t(returnTo === "/" ? "done.later" : "done.laterBack")}</ButtonLink>
        </>
      ) : (
        <>
          <p className="text-[0.88rem] leading-relaxed">{t("done.notSignedIn")}</p>
          <ButtonLink href={authPages.password(returnTo)}>{t("goSignIn")}</ButtonLink>
        </>
      )}
    </AuthCard>
  );
}
