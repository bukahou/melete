"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { useTranslations } from "next-intl";
import { explainFailure, type FailureFacts } from "@/lib/accountFailure";
import { authPages } from "@/lib/authPages";
import { AccountForm } from "./AccountForm";
import { Button } from "./buttons";
import { PasswordField, TextField } from "./fields";
import { Notice } from "./Notice";
import { takeSignInMessage, type SignInMessage } from "./signInMessage";
import { useAccountForm } from "./useAccountForm";

/**
 * 用密码登录。脚本没跑起来时照样能用：浏览器直接提交表单，没成的带着原因回到这一页（failure）。
 */
export function PasswordSignInForm({ returnTo, failure, registrationOpen }: {
  returnTo: string; failure: FailureFacts | null; registrationOpen: boolean;
}) {
  const t = useTranslations("account");
  const [message, setMessage] = useState<SignInMessage | null>(null);
  useEffect(() => {
    const taken = takeSignInMessage();
    if (taken) setMessage(taken);
  }, []);
  const form = useAccountForm({ initial: failure && explainFailure(failure, "signIn"), focusOnAlert: "password" });
  const { busy, submit, post, errorsOf } = form;
  const signIn = submit("signIn", ["username", "password"], async ({ username, password }) => {
    await post("/auth/password", { username, password });
    window.location.replace(returnTo);
    return true;
  });
  const links = "text-accent-ink hover:underline";
  return (
    <AccountForm of={form} method="POST" action="/auth/password" onSubmit={signIn}>
      <input type="hidden" name="return" value={returnTo} />
      {message && !form.alert && <SignInNotice message={message} />}
      <TextField name="username" label={t("usernameOrEmail")} autoComplete="username" autoCapitalize="none" spellCheck={false} errors={errorsOf("username")} />
      <PasswordField name="password" label={t("password")} kind="current" errors={errorsOf("password")} />
      <Button type="submit" disabled={busy}>{t("signIn")}</Button>
      <p className="flex justify-between gap-4 text-[0.85rem]">
        <Link href={authPages.recovery(returnTo)} className={links}>{t("forgot")}</Link>
        {registrationOpen && <Link href={authPages.register(returnTo)} className={links}>{t("registerLink")}</Link>}
      </p>
    </AccountForm>
  );
}

/** 为什么来到登录页：密码改好了、登录失效了…… */
function SignInNotice({ message }: { message: SignInMessage }) {
  const t = useTranslations("account");
  if (message === "passwordChangedBreached") {
    return (
      <>
        <Notice tone="done" title={t("signInMessage.passwordChanged")} />
        <Notice tone="warn" title={t("done.breached")}>{t("done.breachedDetail")}</Notice>
      </>
    );
  }
  return <Notice tone={message === "passwordChanged" || message === "emailChanged" ? "done" : "note"} title={t(`signInMessage.${message}`)} />;
}
