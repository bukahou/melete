/**
 * 第三方登录没成功时，登录页按原因码显示哪一句（messages 里 login 段的键）。
 *
 * 原因码由 api 放在 ?oidc_error= 里（browser 一种由网页的回调页给），⛔ 只用来【查表】、不回显：
 * 直接把 URL 里的文字显示出来，谁都能构造一个带任意提示的链接，借可信域名行骗。
 * 原因码的清单见契约 /auth/oidc/start 的说明。
 */
const MESSAGE_KEYS = new Map([
  ["cancelled", "oidcCancelled"],
  ["state", "oidcState"],
  ["upstream", "oidcUpstream"],
  ["banned", "oidcBanned"],
  ["application", "oidcApplication"],
  ["browser", "oidcBrowser"], // 网页自己给的：这趟登录不是从这个浏览器开始的，或开始得太久了
] as const);

export type LoginErrorKey = typeof MESSAGE_KEYS extends Map<string, infer K> ? K : never;

/** 没见过的原因码按「出了点问题」。 */
export function loginErrorKey(reason: string): LoginErrorKey {
  return (MESSAGE_KEYS as ReadonlyMap<string, LoginErrorKey>).get(reason) ?? "oidcApplication";
}
