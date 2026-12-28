/**
 * 寄过验证码、还没填的那一步，记在这个标签页里（sessionStorage）。
 *
 * 为什么要记：去邮箱看验证码时，手机常把这一页从内存里清掉，回来是重新打开的 —— 不记的话要从头填，而且一分钟内寄不了第二封。
 * ⛔ 只记邮箱、用户名与寄出的时刻，不记验证码与密码；不进网址；用完或过期就删。
 */
export interface PendingMail {
  email: string;
  username?: string;
  sentAt: number;
}

type Purpose = "register" | "recovery";
const keyOf = (purpose: Purpose) => `melete.pendingMail.${purpose}`;

/** @param expiresIn 验证码多少秒过期（接口给的）；过期的当没有 */
export function readPendingMail(purpose: Purpose, expiresIn: number): PendingMail | null {
  try {
    const kept = JSON.parse(sessionStorage.getItem(keyOf(purpose)) ?? "null") as Partial<PendingMail> | null;
    if (typeof kept?.email !== "string" || typeof kept.sentAt !== "number") return null;
    return Date.now() - kept.sentAt < expiresIn * 1000 ? (kept as PendingMail) : null;
  } catch {
    return null;
  }
}

export function keepPendingMail(purpose: Purpose, pending: PendingMail | null): void {
  try {
    if (pending) sessionStorage.setItem(keyOf(purpose), JSON.stringify(pending));
    else sessionStorage.removeItem(keyOf(purpose));
  } catch {
    // 存不了就只留在页面里
  }
}
