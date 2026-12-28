"use client";

import { useTranslations } from "next-intl";
import type { AccountOptions } from "@/lib/accountOptions";
import type { PasswordSetResult } from "@/lib/accountClient";
import { authPages } from "@/lib/authPages";
import { AccountForm } from "./AccountForm";
import { AuthCard } from "./AuthCard";
import { Button } from "./buttons";
import { PasswordField, TextField } from "./fields";
import { PasswordDone, usePasswordDone } from "./PasswordDone";
import { useAccountForm } from "./useAccountForm";

/** 凭管理员给的设定码设密码：管理员建的账号，或重置过密码的。 */
export function SetupForm({ options }: { options: AccountOptions }) {
  const t = useTranslations("account");
  const form = useAccountForm({ focusOnAlert: "code", figures: { hours: Math.round(options.setupCodeExpiresIn / 3600) } });
  const { busy, submit, post, errorsOf } = form;
  const { outcome, finish } = usePasswordDone("/");
  const setUp = submit("setup", ["username", "code", "password"], async ({ username, code, password }) =>
    finish(await post<PasswordSetResult>("/auth/setup/complete", { username, code, password })));

  if (outcome) return <PasswordDone outcome={outcome} returnTo="/" />;
  return (
    <AuthCard title={t("setup.title")} back={{ href: authPages.password("/"), label: t("backToSignIn") }}>
      <AccountForm of={form} onSubmit={setUp}>
        <TextField name="username" label={t("setup.loginName")} autoComplete="username" autoCapitalize="none" spellCheck={false} tip={t("setup.loginNameTip")} errors={errorsOf("username")} />
        <TextField name="code" label={t("setup.code")} autoComplete="one-time-code" autoCapitalize="characters" spellCheck={false} tip={t("setup.codeTip")} errors={errorsOf("code")} />
        <PasswordField name="password" label={t("choosePassword")} kind="new" tip={t("passwordTip", { min: options.password.minLength })} errors={errorsOf("password")} />
        <Button type="submit" disabled={busy}>{t("setup.submit")}</Button>
      </AccountForm>
    </AuthCard>
  );
}
