"use client";

import { useId, useState } from "react";
import { useTranslations } from "next-intl";
import { passwordsDiffer, type FieldName } from "@/lib/accountFailure";
import type { PasswordRules } from "@/lib/passwordRules";
import { PasswordRuleList } from "./PasswordRuleList";
import type { AccountFormState } from "./useAccountForm";

/**
 * 表单的一格：标签、输入框、出错的话、说明。
 * ⭐ 出错的话与说明都用 aria-describedby 挂在输入框上：光标进到这一格时，读屏会念出来。
 */
type FieldProps = {
  name: string;
  label: string;
  tip?: React.ReactNode;
  /** 说明不止一句时（密码的规则）：自己画，外面那一层要带上给它的 id */
  below?: (id: string) => React.ReactNode;
  errors?: string[];
  /** digits = 验证码：大字、字距拉开、数字键盘 */
  look?: "text" | "digits";
} & Pick<React.ComponentProps<"input">, "type" | "autoComplete" | "defaultValue" | "autoFocus" | "inputMode" | "autoCapitalize" | "spellCheck">;

export function TextField({ name, label, tip, errors, look = "text", ...input }: FieldProps) {
  return (
    <Frame label={label} tip={tip} errors={errors}>
      {(aria) => (
        <input {...aria} name={name} {...(look === "digits" ? { inputMode: "numeric" as const } : {})} {...input} data-look={look} />
      )}
    </Frame>
  );
}

/**
 * 设新密码的两格：密码（下面写全规则）、再输一次。注册、找回、凭设定码、改密码都用它。
 *
 * ⭐ 两次不一样当场就说：离开第二格时说，改对了马上收起来；没离开就提交的由 useAccountForm 拦下。
 * codeKept：验证码已经填好、只是密码没过，告诉人不用重新收。
 */
export function NewPasswordFields({ of: { errorsOf }, label, again, rules, codeKept = false }: {
  of: Pick<AccountFormState, "errorsOf">; label: string; again: string; rules: PasswordRules; codeKept?: boolean;
}) {
  const t = useTranslations("account");
  const [typed, setTyped] = useState("");
  const [differs, setDiffers] = useState(false);
  const compare = ({ form }: HTMLInputElement) => {
    const read = (name: FieldName) => String(form ? (new FormData(form).get(name) ?? "") : "");
    return passwordsDiffer(read("password"), read("passwordAgain"));
  };
  return (
    // 改第一格也可能把两次改成一样的，所以听的是整块
    <div className="grid grid-cols-[minmax(0,1fr)] gap-3.5" onInput={(e) => {
      const input = e.target as HTMLInputElement;
      if (input.name === "password") setTyped(input.value);
      if (differs) setDiffers(compare(input));
    }}>
      <PasswordField name="password" label={label} kind="new" errors={errorsOf("password")}
                     tip={codeKept && errorsOf("password") ? t("codeStillGood") : undefined}
                     below={(id) => <PasswordRuleList id={id} rules={rules} value={typed} />} />
      <PasswordField name="passwordAgain" label={again} kind="new" errors={differs ? [t("failures.passwordMismatch")] : errorsOf("passwordAgain")}
                     onBlur={(e) => setDiffers(compare(e.currentTarget))} />
    </div>
  );
}

/** 密码。右边可以切换看不看得见；⛔ 切换不改变交上去的东西。 */
export function PasswordField({ name, label, tip, below, errors, kind, defaultValue, onBlur }: Omit<FieldProps, "look"> & { kind: "current" | "new" } & Pick<React.ComponentProps<"input">, "onBlur">) {
  const t = useTranslations("account");
  const [shown, setShown] = useState(false);
  return (
    <Frame label={label} tip={tip} below={below} errors={errors}>
      {(aria) => (
        <>
          <input {...aria} name={name} type={shown ? "text" : "password"} defaultValue={defaultValue} onBlur={onBlur}
                 autoComplete={kind === "new" ? "new-password" : "current-password"} autoCapitalize="none" spellCheck={false} />
          <button type="button" onClick={() => setShown(!shown)} aria-pressed={shown} aria-label={t("showPassword")}>
            {t(shown ? "hide" : "show")}
          </button>
        </>
      )}
    </Frame>
  );
}

function Frame({ label, tip, below, errors, children }: Pick<FieldProps, "label" | "tip" | "below" | "errors"> & {
  children: (aria: { id: string; "aria-invalid": boolean | undefined; "aria-describedby": string | undefined }) => React.ReactNode;
}) {
  const id = useId();
  const bad = Boolean(errors?.length);
  const describedBy = [bad && `${id}-error`, tip && `${id}-tip`, below && `${id}-below`].filter(Boolean).join(" ") || undefined;
  return (
    <div className="grid grid-cols-[minmax(0,1fr)] gap-1.5 text-[0.8125rem] text-muted">
      <label htmlFor={id} className="font-semibold text-mid">{label}</label>
      <span className="field-box" data-bad={bad || undefined}>
        {children({ id, "aria-invalid": bad || undefined, "aria-describedby": describedBy })}
      </span>
      {bad && <span id={`${id}-error`} className="grid gap-0.5 text-warn">{errors!.map((line) => <span key={line}>{line}</span>)}</span>}
      {tip && <span id={`${id}-tip`} className="leading-relaxed">{tip}</span>}
      {below?.(`${id}-below`)}
    </div>
  );
}

/** 密码管理器靠它知道这个密码是哪个账号的（登录用的邮箱）；人看不见。 */
export function AccountHint({ email }: { email: string }) {
  return <input type="text" autoComplete="username" value={email} readOnly hidden />;
}
