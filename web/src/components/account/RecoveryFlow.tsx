"use client";

import { useLayoutEffect, useState } from "react";
import { useTranslations } from "next-intl";
import type { AccountOptions } from "@/lib/accountOptions";
import { AccountRequestError, type PasswordSetResult } from "@/lib/accountClient";
import { readEmailCode } from "@/lib/accountFailure";
import { authPages } from "@/lib/authPages";
import { AccountForm } from "./AccountForm";
import { AuthCard } from "./AuthCard";
import { Button, ButtonLink, TextButton } from "./buttons";
import { CodeField, ResendHint, codeLengthProblem } from "./codeStep";
import { AccountHint, PasswordField, TextField } from "./fields";
import { PasswordDone, usePasswordDone } from "./PasswordDone";
import { keepPendingMail, readPendingMail } from "./pendingMail";
import { takeRecoveryToken } from "./recoveryLink";
import { useAccountForm } from "./useAccountForm";
import { useResendWait } from "./useResendWait";

/** looking = 还没看过地址里有没有链接带来的随机串（脚本没跑起来之前），这时什么都不画，免得先闪一下别的表单 */
type Step = "looking" | "email" | "code" | "link" | "deadLink";

/**
 * 找回密码：填邮箱 → 收信。之后两条路任选：点信里的按钮（回到这一页，只填新密码），或把信里的验证码填在这里。
 *
 * ⭐ 从链接进来时只显示表单，⛔ 不自动提交、也不先去试一下：邮箱会预先打开信里的链接，一试就把它用掉了。
 * ⭐ 填邮箱之后永远说「如果有账号」：接口不透露哪个邮箱有账号。
 */
export function RecoveryFlow({ options, returnTo }: { options: AccountOptions; returnTo: string }) {
  const t = useTranslations("account");
  const form = useAccountForm();
  const { busy, run, submit, say, unanswered, post, errorsOf } = form;
  const { left, send, waitFrom } = useResendWait(options.code.resendAfter);
  const { outcome, finish } = usePasswordDone(returnTo);
  const [step, setStep] = useState<Step>("looking");
  const [email, setEmail] = useState("");
  const [codeKept, setCodeKept] = useState(false);
  // ⛔ 链接里的随机串只留在这里，不写进存储、不进日志
  const [link, setLink] = useState("");

  useLayoutEffect(() => {
    const takeLink = () => {
      const token = takeRecoveryToken();
      if (!token) return false;
      setLink(token);
      say(null);
      setStep("link");
      return true;
    };
    if (!takeLink()) {
      const pending = readPendingMail("recovery", options.code.expiresIn);
      if (pending) {
        setEmail(pending.email);
        waitFrom(pending.sentAt);
      }
      // 已经拿到链接的不动：开发时这一段会跑两遍
      setStep((now) => (now === "looking" ? (pending ? "code" : "email") : now));
    }
    // 这一页开着时又点开一封信里的链接：地址只变了 # 后面，页面不会重新打开
    window.addEventListener("hashchange", takeLink);
    return () => window.removeEventListener("hashchange", takeLink);
    // eslint-disable-next-line react-hooks/exhaustive-deps -- 只在打开这一页时看一次
  }, []);

  const mailCode = async (to: string) => {
    const sent = await send(() => post("/auth/recovery/code", { email: to }), to === email);
    setEmail(to);
    if (sent) keepPendingMail("recovery", { email: to, sentAt: Date.now() });
    return sent;
  };
  const askForMail = submit("recoveryCode", ["email"], async ({ email: typed }) => {
    // 接口对任何地址都是同一个回答；多半是填成了用户名的，在这里就说
    if (!typed.includes("@")) return say({ field: "email", lines: [{ key: "failures.email" }] });
    await mailCode(typed);
    setCodeKept(false);
    setStep("code");
  });
  const resend = async () => {
    let sent = false;
    await run("recoveryCode", async () => { sent = await mailCode(email); });
    return sent;
  };
  const backToEmail = () => {
    say(null);
    setStep("email");
  };
  const done = (result: PasswordSetResult) => {
    keepPendingMail("recovery", null);
    return finish(result);
  };
  const completeByCode = submit("recovery", ["code", "password"], async ({ code: typed, password }) => {
    const code = readEmailCode(typed);
    const problem = codeLengthProblem(code, options.code.length);
    if (problem) return say(problem);
    setCodeKept(true);
    return done(await post<PasswordSetResult>("/auth/recovery/complete", { email, code, password }));
  });
  const completeByLink = submit("recoveryLink", ["password"], async ({ password }) => {
    try {
      return done(await post<PasswordSetResult>("/auth/recovery/complete", { link, password }));
    } catch (error) {
      // 上一次没等到回答的，多半已经设好了：留在这里说清楚，⛔ 不说「链接失效」
      const dead = error instanceof AccountRequestError && error.facts.reason === "invalid_code" && !unanswered("recoveryLink");
      if (!dead) throw error;
      setLink("");
      setStep("deadLink");
    }
  });

  if (outcome) return <PasswordDone outcome={outcome} returnTo={returnTo} />;

  const back = { href: authPages.password(returnTo), label: t("backToSignIn") };
  const passwordErrors = errorsOf("password");
  const newPassword = (
    <PasswordField name="password" label={t("newPassword")} kind="new" errors={passwordErrors}
                   tip={step === "code" && codeKept && passwordErrors ? t("codeStillGood") : t("passwordTip", { min: options.password.minLength })} />
  );
  switch (step) {
    case "link":
      return (
        <AuthCard title={t("recovery.linkTitle")}>
          <AccountForm key="link" of={form} onSubmit={completeByLink}>
            {newPassword}
            <Button type="submit" disabled={busy}>{t("recovery.submit")}</Button>
          </AccountForm>
          <p className="text-[0.78rem] leading-relaxed text-muted">{t("recovery.linkNote")}</p>
        </AuthCard>
      );
    case "deadLink":
      return (
        <AuthCard title={t("recovery.deadTitle")}>
          <p role="status" className="text-[0.88rem] leading-relaxed">{t("recovery.deadBody", { hours: Math.round(options.recoveryLinkExpiresIn / 3600) })}</p>
          <Button onClick={backToEmail}>{t("recovery.again")}</Button>
          <ButtonLink href={authPages.password(returnTo)} kind="outline">{t("goSignIn")}</ButtonLink>
        </AuthCard>
      );
    case "code":
      return (
        <AuthCard title={t("recovery.codeTitle")} back={back}>
          <p className="text-[0.88rem] leading-relaxed [overflow-wrap:anywhere]">{t.rich("recovery.codeBody", { email, b: (c) => <b className="font-semibold">{c}</b> })}</p>
          <AccountForm key="code" of={form} onSubmit={completeByCode}>
            <AccountHint username={email} />
            <CodeField errors={errorsOf("code")} />
            {newPassword}
            <Button type="submit" disabled={busy}>{t("recovery.submit")}</Button>
          </AccountForm>
          <ResendHint left={left} busy={busy} onResend={resend} />
          <p className="-mt-1.5 text-[0.78rem]"><TextButton onClick={backToEmail} disabled={busy}>{t("recovery.otherEmail")}</TextButton></p>
        </AuthCard>
      );
    default:
      return (
        <AuthCard title={t("recovery.title")} back={back} concealed={step === "looking"}>
          <AccountForm key="email" of={form} onSubmit={askForMail}>
            <TextField name="email" type="email" label={t("email")} defaultValue={email} autoComplete="email" errors={errorsOf("email")} />
            <Button type="submit" disabled={busy}>{t("recovery.send")}</Button>
            <p className="text-[0.78rem] leading-relaxed text-muted">{t("recovery.googleNote")}</p>
          </AccountForm>
        </AuthCard>
      );
  }
}
