"use client";

import { useState } from "react";
import { useTranslations } from "next-intl";
import { TextButton } from "./buttons";
import { TextField } from "./fields";
import type { AccountFormState } from "./useAccountForm";

/** 「发到 某地址 了」，右边可以换一个。 */
export function SentTo({ email, onChange }: { email: string; onChange?: () => void }) {
  const t = useTranslations("account");
  return (
    <div className="flex items-start justify-between gap-3 rounded-[9px] bg-accent-soft px-3.5 py-2.5 text-[0.85rem]">
      <span className="min-w-0 [overflow-wrap:anywhere]">{t.rich("sentTo", { email, b: (c) => <b className="font-semibold">{c}</b> })}</span>
      {onChange && <TextButton onClick={onChange}>{t("useAnother")}</TextButton>}
    </div>
  );
}

export function CodeField({ errors }: { errors?: string[] }) {
  const t = useTranslations("account");
  return <TextField name="code" label={t("code")} look="digits" autoComplete="one-time-code" errors={errors} autoFocus />;
}

/** 没收到时怎么办：倒数完才能再发。 */
export function ResendHint({ left, busy, onResend }: { left: number; busy: boolean; onResend: () => Promise<boolean> }) {
  const t = useTranslations("account");
  const [sentAgain, setSentAgain] = useState(false);
  const again = async () => setSentAgain(await onResend());
  return (
    <div className="text-[0.78rem] leading-relaxed text-muted">
      {left > 0 ? <p>{t("resendIn", { seconds: left })}</p> : (
        <p>{t("notReceived")} <TextButton onClick={() => void again()} disabled={busy}>{t("resend")}</TextButton></p>
      )}
      <p role="status">{sentAgain && left > 0 ? t("sentAgain") : ""}</p>
    </div>
  );
}

/** 验证码位数不对就不用交了：一个码只能错几次。 */
export function codeLengthProblem(code: string, length: number): Parameters<AccountFormState["say"]>[0] {
  return code.length === length ? null : { field: "code", lines: [{ key: "failures.codeLength", values: { length } }] };
}
