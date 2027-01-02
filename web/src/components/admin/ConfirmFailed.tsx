import { useTranslations } from "next-intl";
import { loginErrorKey } from "@/lib/loginError";
import { Notice } from "@/components/account/Notice";

/** 去第三方那边确认本人、没确认成就回来了：说清是怎么回事。原因码只用来查表，⛔ 不回显。 */
export function ConfirmFailed({ reason }: { reason?: string }) {
  const login = useTranslations("login");
  const t = useTranslations("admin");
  if (!reason) return null;
  return <div className="mt-6 max-w-[40rem]"><Notice tone="problem" title={login(loginErrorKey(reason))}>{t("confirmFailed")}</Notice></div>;
}
