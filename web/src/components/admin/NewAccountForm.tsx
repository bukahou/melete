"use client";

import { useEffect, useRef, useState } from "react";
import { useRouter } from "next/navigation";
import { useTranslations } from "next-intl";
import type { AccountOptions } from "@/lib/accountOptions";
import { readReauthMethod } from "@/lib/accountValues";
import type { AccountOverview, AdminUser, SetupCode } from "@/lib/claims";
import { AccountForm, SubmitOrCancel } from "@/components/account/AccountForm";
import { Button, ButtonLink } from "@/components/account/buttons";
import { TextField } from "@/components/account/fields";
import { Notice } from "@/components/account/Notice";
import { useAccountForm } from "@/components/account/useAccountForm";
import { useReauth } from "@/components/account/useReauth";
import { CheckField } from "./CheckField";
import { SetupCodeCard } from "./SetupCodeCard";

const HERE = "/admin/users/new";

/**
 * 新建一个用户名 + 密码的账号。管理员不经手密码：建好之后把登录名、设定码、设定页发给本人，由本人自己设。
 *
 * askAtOnce：登录有一段时间了的，一打开就先问，免得填完才说要确认；刚去确认过、没确认成回来的不追着问。
 */
export function NewAccountForm({ me, options, askAtOnce }: { me: AccountOverview; options: AccountOptions; askAtOnce: boolean }) {
  const t = useTranslations("admin.create");
  const account = useTranslations("account");
  const router = useRouter();
  const form = useAccountForm({ returnTo: HERE });
  const { busy, submit, run, post, errorsOf } = form;
  const { ask, guard, dialog } = useReauth({ username: me.username ?? "", windowSeconds: options.reauthWindow, toDo: "manage", returnTo: HERE });
  const [created, setCreated] = useState<{ user: AdminUser; setupCode?: SetupCode } | null>(null);
  const asked = useRef(false);
  useEffect(() => {
    if (!askAtOnce || me.recentAuthFor > 0 || asked.current) return;
    asked.current = true;
    const method = readReauthMethod(me.reauthMethod);
    if (method) void ask(method);
  });

  const create = submit("createAccount", ["username"], async ({ username, name, email }) => {
    const emailVerified = email !== "" && new FormData(form.form.current!).has("emailVerified");
    await guard(async () => {
      setCreated(await post("/auth/admin/accounts", { username, name, email, emailVerified: emailVerified ? "yes" : "" }));
    });
  });
  const issueAgain = (userId: string) => run("issueSetupCode", async () => {
    await guard(async () => {
      const { setupCode } = await post<{ setupCode: SetupCode }>("/auth/admin/setup-code", { userId });
      setCreated((c) => c && { ...c, setupCode });
    });
  });

  if (created) {
    return (
      <section className="mx-auto grid max-w-[30rem] grid-cols-[minmax(0,1fr)] gap-4">
        <h2 role="status" className="text-[1.05rem] font-semibold">{t(created.setupCode ? "done" : "doneWithoutCode")}</h2>
        {created.setupCode ? (
          <>
            <p className="text-[0.88rem] leading-relaxed">{t("handOver")}</p>
            <SetupCodeCard code={created.setupCode} />
          </>
        ) : (
          <>
            <p className="text-[0.88rem] leading-relaxed">{t("noCode", { name: created.user.username ?? created.user.displayName })}</p>
            {form.alert && <Notice tone="problem" title={form.alert.title} />}
            <Button disabled={busy} onClick={() => void issueAgain(created.user.id)}>{t("issueAgain")}</Button>
          </>
        )}
        <ButtonLink href="/admin" kind="outline">{t("backToList")}</ButtonLink>
        {dialog}
      </section>
    );
  }
  return (
    <div className="mx-auto max-w-[30rem]">
      <AccountForm of={form} onSubmit={create}>
        <TextField name="username" label={account("username")} autoComplete="off" autoCapitalize="none" spellCheck={false}
                   tip={account("usernameTip", { min: options.username.minLength, max: options.username.maxLength })} errors={errorsOf("username")} autoFocus={!askAtOnce || me.recentAuthFor > 0} />
        <TextField name="name" label={t("name")} autoComplete="off" tip={t("nameTip")} errors={errorsOf("name")} />
        <TextField name="email" type="email" label={t("email")} autoComplete="off" errors={errorsOf("email")} />
        <CheckField name="emailVerified" label={t("verified")} tip={t("verifiedTip")} />
        <SubmitOrCancel busy={busy} submit={t("submit")} onCancel={() => router.push("/admin")} />
      </AccountForm>
      {dialog}
    </div>
  );
}
