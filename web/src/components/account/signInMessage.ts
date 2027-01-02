import type { AccountFlow } from "@/lib/accountFailure";
import { authPages } from "@/lib/authPages";

/**
 * 送去登录页时要说的一句话，用一次就没了。
 * 只在这个标签页里传（sessionStorage），⛔ 不放进网址：网址进日志，也谁都能构造。
 */
const KEY = "melete.signInMessage";

export const MESSAGES = ["signedOut", "passwordChanged", "passwordChangedBreached", "passwordMaybeChanged", "emailChanged", "emailMaybeChanged"] as const;
export type SignInMessage = (typeof MESSAGES)[number];

/**
 * 做这一步时接口说登录已经失效，去登录页要说哪一句。
 *
 * 改密码、验证邮箱做成之后，手里的登录就作废了：上一次没等到回答、再交一次却说登录失效，多半是已经做成了，⛔ 不要只说登录过期。
 * @param retried 上一次做这一步没等到回答
 */
export function messageWhenSignedOut(flow: AccountFlow, retried: boolean): SignInMessage {
  return (retried && MAYBE_DONE[flow]) || "signedOut";
}
const MAYBE_DONE: Partial<Record<AccountFlow, SignInMessage>> = { changePassword: "passwordMaybeChanged", changeEmail: "emailMaybeChanged" };

/** 登录已经不算数了：去登录页，说清是怎么回事；登录好回到 returnTo。整页打开，应用外壳跟着换。 */
export function leaveForSignIn(message: SignInMessage, returnTo: string): void {
  try {
    sessionStorage.setItem(KEY, message);
  } catch {
    // 存不了（浏览器禁用了）就不说这一句，照样去登录
  }
  window.location.assign(authPages.signIn(returnTo));
}

export function takeSignInMessage(): SignInMessage | null {
  try {
    const kept = sessionStorage.getItem(KEY);
    sessionStorage.removeItem(KEY);
    return MESSAGES.find((m) => m === kept) ?? null;
  } catch {
    return null;
  }
}
