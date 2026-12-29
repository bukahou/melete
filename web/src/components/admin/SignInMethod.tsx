import { useTranslations } from "next-intl";
import { readSignInMethod } from "@/lib/accountValues";
import type { AdminUser } from "@/lib/claims";
import { GoogleMark } from "@/components/account/GoogleMark";

/**
 * 这个人用什么登录：Google / 密码 / 还没设密码。同一个邮箱可能有两个账号，靠它分得出。
 * full：不在「各用什么登录」那一列里时用，话说全一点。
 */
export function SignInMethod({ user, full = false }: { user: AdminUser; full?: boolean }) {
  const t = useTranslations("admin.how");
  const method = readSignInMethod(user.signInMethod);
  if (method === "password") {
    return user.passwordSet ? <>{t("password")}</> : <span className="text-caution">{t(full ? "notSetFull" : "notSet")}</span>;
  }
  if (method !== "third_party") return <>{t("unknown")}</>;
  if (!user.providerName) return <>{t("thirdParty")}</>;
  return <span className="inline-flex items-center gap-1.5">{user.providerName === "Google" && <GoogleMark />}{user.providerName}</span>;
}

/** 名字下面那一行：登录名与邮箱；没有的不写。 */
export const contactOf = (user: AdminUser): string => [user.username, user.email].filter(Boolean).join(" · ");
