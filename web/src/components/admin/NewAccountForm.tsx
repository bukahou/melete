"use client";

import { useEffect, useRef, useState } from "react";
import { useRouter } from "next/navigation";
import { useTranslations } from "next-intl";
import type { AccountOptions } from "@/lib/accountOptions";
import { readReauthMethod } from "@/lib/accountValues";
import type { AccountOverview, AdminUser, SetupCode, SetupCodeSent } from "@/lib/claims";
import { AccountForm, SubmitOrCancel } from "@/components/account/AccountForm";
import { Button, ButtonLink } from "@/components/account/buttons";
import { TextField } from "@/components/account/fields";
import { Notice } from "@/components/account/Notice";
import { useAccountForm } from "@/components/account/useAccountForm";
import { useReauth } from "@/components/account/useReauth";
import { ChoiceField } from "./ChoiceField";
import { SetupCodeCard } from "./SetupCodeCard";

const HERE = "/admin/users/new";

/**
 * 新建一个邮箱 + 密码的账号。管理员不经手密码：设定码寄到本人的邮箱，或由管理员转交，由本人自己设。
 *
 * ⭐ 登录只认验证过的邮箱，所以只有两种选法：寄过去（本人凭它设好密码，邮箱就算验证过），或管理员确认过这是本人的邮箱、自己转交。
 *
 * askAtOnce：登录有一段时间了的，一打开就先问，免得填完才说要确认；刚去确认过、没确认成回来的不追着问。
 */
export function NewAccountForm({ me, options, askAtOnce }: { me: AccountOverview; options: AccountOptions; askAtOnce: boolean }) {
  const t = useTranslations("admin.create");
  const account = useTranslations("account");
  const router = useRouter();
  const form = useAccountForm({ returnTo: HERE });
  const { busy, submit, run, post, errorsOf } = form;
  const { ask, guard, dialog } = useReauth({ email: me.email ?? "", windowSeconds: options.reauthWindow, toDo: "manage", returnTo: HERE });
  const [created, setCreated] = useState<{ user: AdminUser; setupCode?: SetupCode; setupCodeSent?: SetupCodeSent } | null>(null);
  const [handOver, setHandOver] = useState("send");
  const asked = useRef(false);
  useEffect(() => {
    if (!askAtOnce || me.recentAuthFor > 0 || asked.current) return;
    asked.current = true;
    const method = readReauthMethod(me.reauthMethod);
    if (method) void ask(method);
  });

  const create = submit("createAccount", ["email", "name"], async ({ name, email }) => {
    const chosen = String(new FormData(form.form.current!).get("handOver") ?? "send");
    setHandOver(chosen); // 码没发出来、要再发一次时，还照这样交
    await guard(async () => {
      setCreated(await post("/auth/admin/accounts", { name, email, handOver: chosen }));
    });
  });
  const issueAgain = (userId: string) => run("issueSetupCode", async () => {
    await guard(async () => {
      const issued = await post<{ setupCode?: SetupCode; setupCodeSent?: SetupCodeSent }>("/auth/admin/setup-code", { userId, handOver });
      setCreated((c) => c && { ...c, ...issued });
    });
  });

  if (created) {
    return (
      <section className="mx-auto grid max-w-[30rem] grid-cols-[minmax(0,1fr)] gap-4">
        <h2 role="status" className="text-[1.05rem] font-semibold">{t(created.setupCode || created.setupCodeSent ? "done" : "doneWithoutCode")}</h2>
        {created.setupCode ? (
          <>
            <p className="text-[0.88rem] leading-relaxed">{t("handOver")}</p>
            <SetupCodeCard code={created.setupCode} />
          </>
        ) : created.setupCodeSent ? (
          <p className="text-[0.88rem] leading-relaxed [overflow-wrap:anywhere]">
            {t("mailed", { email: created.setupCodeSent.email, hours: Math.round(created.setupCodeSent.expiresIn / 3600) })}
          </p>
        ) : (
          <>
            <p className="text-[0.88rem] leading-relaxed">{t("noCode", { name: created.user.displayName })}</p>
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
        <TextField name="email" type="email" label={account("email")} autoComplete="off" tip={t("emailTip")} errors={errorsOf("email")} autoFocus={!askAtOnce || me.recentAuthFor > 0} />
        <TextField name="name" label={account("name")} autoComplete="off" tip={t("nameTip", { max: options.nameMaxLength })} errors={errorsOf("name")} />
        <fieldset className="grid gap-2.5">
          <legend className="mb-2 text-[0.82rem] text-muted">{t("delivery")}</legend>
          <ChoiceField name="handOver" value="send" label={t("send")} tip={t(options.mailAvailable ? "sendTip" : "sendOff")} defaultChecked={options.mailAvailable} disabled={!options.mailAvailable} />
          <ChoiceField name="handOver" value="return" label={t("return")} tip={t("returnTip")} defaultChecked={!options.mailAvailable} />
        </fieldset>
        <SubmitOrCancel busy={busy} submit={t("submit")} onCancel={() => router.push("/admin")} />
      </AccountForm>
      {dialog}
    </div>
  );
}
