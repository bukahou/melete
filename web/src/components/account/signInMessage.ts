/**
 * 送去登录页时要说的一句话，用一次就没了。
 * 只在这个标签页里传（sessionStorage），⛔ 不放进网址：网址进日志，也谁都能构造。
 */
const KEY = "melete.signInMessage";

const MESSAGES = ["signedOut", "passwordChanged", "passwordChangedBreached", "passwordMaybeChanged", "emailChanged"] as const;
export type SignInMessage = (typeof MESSAGES)[number];

/** 登录已经不算数了：去登录页，说清是怎么回事；登录好回到 returnTo。整页打开，应用外壳跟着换。 */
export function leaveForSignIn(message: SignInMessage, returnTo: string): void {
  try {
    sessionStorage.setItem(KEY, message);
  } catch {
    // 存不了（浏览器禁用了）就不说这一句，照样去登录
  }
  window.location.assign(`/auth/login/password?return=${encodeURIComponent(returnTo)}`);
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
