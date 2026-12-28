"use client";

import { useState } from "react";
import { useTranslations } from "next-intl";
import type { AccountOptions } from "@/lib/accountOptions";
import { readEmailCode } from "@/lib/accountFailure";
import { AccountForm, Panel, SubmitOrCancel } from "./AccountForm";
import { CodeField, ResendHint, SentTo, codeLengthProblem } from "./codeStep";
import { AccountHint, PasswordField } from "./fields";
import { leaveForSignIn } from "./signInMessage";
import { useAccountForm } from "./useAccountForm";
import { useResendWait } from "./useResendWait";

/**
 * 改密码：往自己的邮箱要一个验证码（确认是本人，不用旧密码）→ 填验证码与新密码。
 * 做成之后全部设备都退出，包括这一台：送去登录页，用新密码登录好再回来。
 */
export function PasswordPanel({ username, email, options, onCancel }: { username: string; email: string; options: AccountOptions; onCancel: () => void }) {
  const t = useTranslations("account");
  const form = useAccountForm();
  const { busy, run, submit, say, post, errorsOf } = form;
  const { left, send } = useResendWait(options.code.resendAfter);
  const [sent, setSent] = useState(false);
  const [codeKept, setCodeKept] = useState(false);

  const mailCode = () => send(() => post("/auth/account/password/code"), sent);
  const askForCode = submit("passwordCode", [], async () => {
    await mailCode();
    setSent(true);
  });
  const resend = async () => {
    let again = false;
    await run("passwordCode", async () => { again = await mailCode(); });
    return again;
  };
  const change = submit("changePassword", ["code", "password"], async ({ code: typed, password }) => {
    const code = readEmailCode(typed);
    const problem = codeLengthProblem(code, options.code.length);
    if (problem) return say(problem);
    setCodeKept(true);
    const { passwordBreached } = await post<{ passwordBreached: boolean }>("/auth/account/password", { code, password });
    leaveForSignIn(passwordBreached ? "passwordChangedBreached" : "passwordChanged", "/me");
    return true;
  });

  const passwordErrors = errorsOf("password");
  return (
    <Panel title={t("passwordPanel.title")}>
      {sent ? (
        <AccountForm key="code" of={form} onSubmit={change}>
          <AccountHint username={username} />
          <SentTo email={email} />
          <CodeField errors={errorsOf("code")} />
          <ResendHint left={left} busy={busy} onResend={resend} />
          <PasswordField name="password" label={t("newPassword")} kind="new" errors={passwordErrors}
                         tip={codeKept && passwordErrors ? t("codeStillGood") : t("passwordTip", { min: options.password.minLength })} />
          <p className="text-[0.78rem] leading-relaxed text-muted">{t("passwordPanel.note")}</p>
          <SubmitOrCancel busy={busy} submit={t("passwordPanel.submit")} onCancel={onCancel} />
        </AccountForm>
      ) : (
        <AccountForm key="send" of={form} onSubmit={askForCode}>
          <p className="text-[0.85rem] leading-relaxed [overflow-wrap:anywhere]">{t.rich("passwordPanel.send", { email, b: (c) => <b className="font-semibold">{c}</b> })}</p>
          <SubmitOrCancel busy={busy} submit={t("sendCode")} onCancel={onCancel} />
        </AccountForm>
      )}
    </Panel>
  );
}
