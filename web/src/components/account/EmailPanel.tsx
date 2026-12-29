"use client";

import { useState } from "react";
import { useRouter } from "next/navigation";
import { useTranslations } from "next-intl";
import type { AccountOptions } from "@/lib/accountOptions";
import type { AccountOverview } from "@/lib/claims";
import { AccountRequestError } from "@/lib/accountClient";
import { readEmailCode } from "@/lib/accountFailure";
import { AccountForm, Panel, SubmitOrCancel } from "./AccountForm";
import { CodeField, ResendHint, SentTo, codeLengthProblem } from "./codeStep";
import { TextField } from "./fields";
import { useAccountForm } from "./useAccountForm";
import { useReauth } from "./useReauth";
import { useResendWait } from "./useResendWait";

/** signedIn 为 false = 换好了，但这台要重新登录 */
export interface EmailChanged { email: string; signedIn: boolean }

/**
 * 换邮箱：填新邮箱 → 填新邮箱收到的验证码。登录有一段时间了的，接口会要求先确认是本人（useReauth），确认完接着做。
 *
 * 还没有邮箱的是加一个；有、但没验证过的，把原来的地址填好，走的是同样两步。
 */
export function EmailPanel({ account, options, onCancel, onDone }: {
  account: AccountOverview; options: AccountOptions; onCancel: () => void; onDone: (changed: EmailChanged) => void;
}) {
  const t = useTranslations("account");
  const router = useRouter();
  const form = useAccountForm();
  const { busy, run, submit, say, unanswered, post, errorsOf } = form;
  const { left, send } = useResendWait(options.code.resendAfter);
  const { guard, dialog } = useReauth({ username: account.username ?? "", windowSeconds: options.reauthWindow, toDo: "changeEmail" });
  const [address, setAddress] = useState("");
  const [step, setStep] = useState<"address" | "code">("address");
  const verifying = Boolean(account.email) && !account.emailVerified;

  /** @returns null = 没有确认本人，什么都没做 */
  const mailCode = async (to: string): Promise<boolean | null> => {
    let sent = false;
    const confirmed = await guard(async () => { sent = await send(() => post("/auth/account/email/code", { email: to }), to === address); });
    return confirmed ? sent : null;
  };
  const askForCode = submit("emailCode", ["email"], async ({ email }) => {
    if ((await mailCode(email)) === null) return;
    setAddress(email);
    setStep("code");
  });
  const resend = async () => {
    let again = false;
    await run("emailCode", async () => { again = (await mailCode(address)) === true; });
    return again;
  };
  const confirm = submit("changeEmail", ["code"], async ({ code: typed }) => {
    const code = readEmailCode(typed);
    const problem = codeLengthProblem(code, options.code.length);
    if (problem) return say(problem);
    const lost = unanswered("changeEmail");
    let changed: EmailChanged | null = null;
    try {
      await guard(async () => { changed = await post<EmailChanged>("/auth/account/email", { code }); });
    } catch (error) {
      // 上一次没等到回答：可能已经换好了，重新读一遍让人看见。登录失效了的读不了，由登录页去说
      if (lost && !(error instanceof AccountRequestError && error.signedOut)) router.refresh();
      throw error;
    }
    if (changed) onDone(changed);
  });

  return (
    <Panel title={t(verifying ? "emailPanel.verifyTitle" : account.email ? "emailPanel.title" : "emailPanel.addTitle")}>
      {step === "address" ? (
        <AccountForm key="address" of={form} onSubmit={askForCode}>
          <TextField name="email" type="email" label={t(verifying ? "email" : "emailPanel.newEmail")} defaultValue={address || (verifying ? account.email : "")} autoComplete="email"
                     tip={t(verifying ? "emailPanel.verifyTip" : "emailPanel.tip")} errors={errorsOf("email")} autoFocus />
          <SubmitOrCancel busy={busy} submit={t("sendCode")} onCancel={onCancel} />
        </AccountForm>
      ) : (
        <AccountForm key="code" of={form} onSubmit={confirm}>
          <SentTo email={address} onChange={() => { say(null); setStep("address"); }} />
          <CodeField errors={errorsOf("code")} />
          <ResendHint left={left} busy={busy} onResend={resend} />
          <SubmitOrCancel busy={busy} submit={t(verifying ? "emailPanel.verifySubmit" : "emailPanel.submit")} onCancel={onCancel} />
        </AccountForm>
      )}
      {dialog}
    </Panel>
  );
}
