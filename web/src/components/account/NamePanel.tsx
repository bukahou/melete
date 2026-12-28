"use client";

import { useTranslations } from "next-intl";
import { AccountForm, Panel, SubmitOrCancel } from "./AccountForm";
import { TextField } from "./fields";
import { useAccountForm } from "./useAccountForm";

export function NamePanel({ name, maxLength, onCancel, onDone }: { name: string; maxLength: number; onCancel: () => void; onDone: () => void }) {
  const t = useTranslations("account");
  const form = useAccountForm();
  const { busy, submit, post, errorsOf } = form;
  const save = submit("rename", ["name"], async (values) => {
    await post("/auth/account/name", { name: values.name });
    onDone();
  });
  return (
    <Panel title={t("renamePanel.title")}>
      <AccountForm of={form} onSubmit={save}>
        <TextField name="name" label={t("name")} defaultValue={name} autoComplete="nickname" tip={t("renamePanel.tip", { max: maxLength })} errors={errorsOf("name")} autoFocus />
        <SubmitOrCancel busy={busy} submit={t("renamePanel.submit")} onCancel={onCancel} />
      </AccountForm>
    </Panel>
  );
}
