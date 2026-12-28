"use client";

import { useTranslations } from "next-intl";
import { Button } from "./buttons";
import { Notice } from "./Notice";
import type { AccountFormState } from "./useAccountForm";

/**
 * 账号的表单外框：没做成的说在最上面，下面一格一格。校验由接口做，⛔ 不用浏览器自带的气泡（说的话不归我们管，也不分中日）。
 *
 * ⭐ method 一定要是 POST：脚本还没跑起来就按了提交，浏览器会自己交；缺省的 GET 会把密码、验证码写进网址与访问日志。
 */
export function AccountForm({ of, children, ...form }: { of: AccountFormState } & Omit<React.ComponentProps<"form">, "ref" | "noValidate" | "className">) {
  return (
    <form method="POST" {...form} ref={of.form} noValidate className="grid grid-cols-[minmax(0,1fr)] gap-3.5">
      {of.alert && <Notice tone="problem" title={of.alert.title}>{of.alert.detail}</Notice>}
      {children}
    </form>
  );
}

/** 「我的」里就地展开的一块：白底、细边，与上面的行分得开。 */
export function Panel({ title, children }: { title: string; children: React.ReactNode }) {
  return (
    <section aria-label={title} className="grid grid-cols-[minmax(0,1fr)] gap-3 rounded-xl border border-line bg-tile p-4">
      <h3 className="text-[0.9rem] font-semibold">{title}</h3>
      {children}
    </section>
  );
}

/** 就地展开的表单与小窗底下的两个按钮。 */
export function SubmitOrCancel({ busy, submit, onCancel }: { busy: boolean; submit: string; onCancel: () => void }) {
  const t = useTranslations("account");
  return (
    <div className="flex gap-2.5">
      <Button type="submit" size="small" disabled={busy}>{submit}</Button>
      <Button size="small" kind="outline" disabled={busy} onClick={onCancel}>{t("cancel")}</Button>
    </div>
  );
}
