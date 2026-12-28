"use client";

import { useId, useState } from "react";
import { useTranslations } from "next-intl";

/**
 * 表单的一格：标签、输入框、出错的话、说明。
 * ⭐ 出错的话与说明都用 aria-describedby 挂在输入框上：光标进到这一格时，读屏会念出来。
 * ⭐ 手机上字号不小于 16px：再小的话 iOS 的浏览器一点进输入框就把整页放大。
 */
type FieldProps = {
  name: string;
  label: string;
  tip?: React.ReactNode;
  errors?: string[];
  /** digits = 验证码：大字、字距拉开、数字键盘 */
  look?: "text" | "digits";
} & Pick<React.ComponentProps<"input">, "type" | "autoComplete" | "defaultValue" | "autoFocus" | "inputMode" | "autoCapitalize" | "spellCheck">;

const INPUT = "min-w-0 flex-1 rounded-lg bg-transparent px-3 py-2.5 text-ink outline-none";

export function TextField({ name, label, tip, errors, look = "text", ...input }: FieldProps) {
  return (
    <Frame label={label} tip={tip} errors={errors}>
      {(aria) => (
        <input {...aria} name={name} {...(look === "digits" ? { inputMode: "numeric" as const } : {})} {...input}
               className={`${INPUT} ${look === "digits" ? "text-[1.2rem] tabular-nums tracking-[0.35em]" : "text-base md:text-[0.94rem]"}`} />
      )}
    </Frame>
  );
}

/** 密码。右边可以切换看不看得见；⛔ 切换不改变交上去的东西。 */
export function PasswordField({ name, label, tip, errors, kind, defaultValue }: Omit<FieldProps, "look"> & { kind: "current" | "new" }) {
  const t = useTranslations("account");
  const [shown, setShown] = useState(false);
  return (
    <Frame label={label} tip={tip} errors={errors}>
      {(aria) => (
        <>
          <input {...aria} name={name} type={shown ? "text" : "password"} defaultValue={defaultValue}
                 autoComplete={kind === "new" ? "new-password" : "current-password"} autoCapitalize="none" spellCheck={false}
                 className={`${INPUT} text-base md:text-[0.94rem]`} />
          <button type="button" onClick={() => setShown(!shown)} aria-pressed={shown} aria-label={t("showPassword")}
                  className="shrink-0 self-stretch rounded-lg px-3 text-[0.8rem] font-medium text-accent-ink">
            {t(shown ? "hide" : "show")}
          </button>
        </>
      )}
    </Frame>
  );
}

function Frame({ label, tip, errors, children }: {
  label: string; tip?: React.ReactNode; errors?: string[];
  children: (aria: { id: string; "aria-invalid": boolean | undefined; "aria-describedby": string | undefined }) => React.ReactNode;
}) {
  const id = useId();
  const bad = Boolean(errors?.length);
  const describedBy = [bad && `${id}-error`, tip && `${id}-tip`].filter(Boolean).join(" ") || undefined;
  return (
    <div className="grid grid-cols-[minmax(0,1fr)] gap-1.5 text-[0.82rem] text-muted">
      <label htmlFor={id}>{label}</label>
      <span className={`flex items-center rounded-lg border bg-tile transition-shadow focus-within:ring-2 ${bad ? "border-warn focus-within:ring-warn/25" : "border-line focus-within:border-accent-ink focus-within:ring-accent-ink/25"}`}>
        {children({ id, "aria-invalid": bad || undefined, "aria-describedby": describedBy })}
      </span>
      {bad && <span id={`${id}-error`} className="grid gap-0.5 text-[0.78rem] text-warn">{errors!.map((line) => <span key={line}>{line}</span>)}</span>}
      {tip && <span id={`${id}-tip`} className="text-[0.78rem] leading-relaxed">{tip}</span>}
    </div>
  );
}

/** 密码管理器靠它知道这个密码是哪个账号的；人看不见。 */
export function AccountHint({ username }: { username: string }) {
  return <input type="text" autoComplete="username" value={username} readOnly hidden />;
}
