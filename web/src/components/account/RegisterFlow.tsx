"use client";

import { useLayoutEffect, useState } from "react";
import { useTranslations } from "next-intl";
import type { AccountOptions } from "@/lib/accountOptions";
import type { PasswordSetResult } from "@/lib/accountClient";
import { readEmailCode } from "@/lib/accountFailure";
import { authPages } from "@/lib/authPages";
import { AccountForm } from "./AccountForm";
import { AuthCard } from "./AuthCard";
import { Button } from "./buttons";
import { CodeField, ResendHint, SentTo, codeLengthProblem } from "./codeStep";
import { AccountHint, PasswordField, TextField } from "./fields";
import { Notice } from "./Notice";
import { PasswordDone, usePasswordDone } from "./PasswordDone";
import { keepPendingMail, readPendingMail } from "./pendingMail";
import { useAccountForm } from "./useAccountForm";
import { useResendWait } from "./useResendWait";

/**
 * 注册，两步：用户名和邮箱 → 验证码和密码。
 *
 * ⭐ 邮箱已经有账号时页面照样说「已发送」，只有本人从信里知道（接口也是同一个回答）。
 * 第 1 步填的在第 2 步要再交一次：留在页面里，另在 sessionStorage 记一份（理由见 pendingMail.ts）。
 */
export function RegisterFlow({ options, returnTo }: { options: AccountOptions; returnTo: string }) {
  const t = useTranslations("account");
  const form = useAccountForm();
  const { busy, run, submit, say, post, errorsOf } = form;
  const { left, send, waitFrom } = useResendWait(options.code.resendAfter);
  const { outcome, finish } = usePasswordDone(returnTo);
  const [applicant, setApplicant] = useState<{ username: string; email: string } | null>(null);
  const [step, setStep] = useState<"identity" | "code">("identity");
  const [codeKept, setCodeKept] = useState(false);

  useLayoutEffect(() => {
    const pending = readPendingMail("register", options.code.expiresIn);
    if (!pending?.username) return;
    setApplicant({ username: pending.username, email: pending.email });
    setStep("code");
    waitFrom(pending.sentAt);
    // eslint-disable-next-line react-hooks/exhaustive-deps -- 只在打开这一页时看一次
  }, []);

  const mailCode = async (next: { username: string; email: string }) => {
    const sent = await send(() => post("/auth/register/code", next), next.email === applicant?.email);
    setApplicant(next);
    if (sent) keepPendingMail("register", { ...next, sentAt: Date.now() });
    return sent;
  };
  const askForCode = submit("registerCode", ["username", "email"], async ({ username, email }) => {
    await mailCode({ username, email });
    setCodeKept(false);
    setStep("code");
  });
  const resend = async () => {
    let sent = false;
    await run("registerCode", async () => { sent = applicant !== null && (await mailCode(applicant)); });
    return sent;
  };
  const register = submit("register", ["code", "password"], async ({ code: typed, password }) => {
    const code = readEmailCode(typed);
    const problem = codeLengthProblem(code, options.code.length);
    if (problem || !applicant) return say(problem);
    setCodeKept(true); // 到这里验证码已经填好：密码不合格时告诉人它还能用
    const result = await post<PasswordSetResult>("/auth/register/complete", { ...applicant, code, password });
    keepPendingMail("register", null);
    return finish(result);
  });

  if (outcome) return <PasswordDone registered outcome={outcome} returnTo={returnTo} />;

  const back = { href: authPages.password(returnTo), label: t("backToSignIn") };
  if (step === "identity" || !applicant) {
    return (
      <AuthCard title={t("register.title")} back={back}>
        <p className="-mt-2.5 text-[0.8rem] text-muted">{t("register.step", { n: 1 })}</p>
        <AccountForm key="identity" of={form} onSubmit={askForCode}>
          <TextField name="username" label={t("username")} defaultValue={applicant?.username} autoComplete="username" autoCapitalize="none" spellCheck={false}
                     tip={t("usernameTip", { min: options.username.minLength, max: options.username.maxLength })} errors={errorsOf("username")} />
          <TextField name="email" type="email" label={t("email")} defaultValue={applicant?.email} autoComplete="email" tip={t("register.emailTip")} errors={errorsOf("email")} />
          <Button type="submit" disabled={busy}>{t("sendCode")}</Button>
        </AccountForm>
        <Notice tone="note" title={t("register.googleTitle")}>{t("register.googleDetail")}</Notice>
      </AuthCard>
    );
  }
  const passwordErrors = errorsOf("password");
  return (
    <AuthCard title={t("register.title")} back={back}>
      <p className="-mt-2.5 text-[0.8rem] text-muted">{t("register.step", { n: 2 })}</p>
      <AccountForm key="code" of={form} onSubmit={register}>
        <AccountHint username={applicant.username} />
        <SentTo email={applicant.email} onChange={() => { say(null); setStep("identity"); }} />
        <CodeField errors={errorsOf("code")} />
        <ResendHint left={left} busy={busy} onResend={resend} />
        <PasswordField name="password" label={t("choosePassword")} kind="new" errors={passwordErrors}
                       tip={codeKept && passwordErrors ? t("codeStillGood") : t("passwordTip", { min: options.password.minLength })} />
        <Button type="submit" disabled={busy}>{t("register.submit")}</Button>
      </AccountForm>
    </AuthCard>
  );
}
