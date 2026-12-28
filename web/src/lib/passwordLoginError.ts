/**
 * 密码登录没成功时，登录页显示哪一句（messages 里 login 段的键）。
 *
 * 原因放在网址里（?error=，被限时另带 &wait= 分钟数），⛔ 只用来【查表】、不回显：
 * 直接把 URL 里的文字显示出来，谁都能构造一个带任意提示的链接，借可信域名行骗。
 */
export type PasswordLoginError = "credentials" | "rate" | "disabled";

const MESSAGE_KEYS = new Map([
  ["credentials", "badCredentials"],
  ["rate", "rateLimited"],
  ["disabled", "oidcBanned"],
] as const satisfies readonly (readonly [PasswordLoginError, string])[]);

type MessageKey = "badCredentials" | "rateLimited" | "rateLimitedFor" | "oidcBanned";

/** 接口最多让人等一小时左右；再大的是手改的网址 */
const MAX_WAIT_MINUTES = 120;

/** 没见过的原因按「用户名或密码错误」。 */
export function passwordLoginMessage(error: string, wait?: string): { key: MessageKey; minutes?: number } {
  const key = (MESSAGE_KEYS as ReadonlyMap<string, MessageKey>).get(error) ?? "badCredentials";
  const minutes = /^\d{1,3}$/.test(wait ?? "") ? Number(wait) : 0;
  if (key === "rateLimited" && minutes >= 1 && minutes <= MAX_WAIT_MINUTES) return { key: "rateLimitedFor", minutes };
  return { key };
}

/** 接口说的「还要等多少秒」→ 给人看的分钟数，进一。 */
export function waitMinutes(retryAfterSeconds: unknown): number | null {
  return typeof retryAfterSeconds === "number" && retryAfterSeconds > 0 ? Math.ceil(retryAfterSeconds / 60) : null;
}
