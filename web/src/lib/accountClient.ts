import type { FailureFacts } from "./accountFailure";

/**
 * 页面上的脚本 → 本站的路由（app/auth/…）。只在浏览器里用。
 * ⛔ 交上去的东西只在请求体里，不进网址。
 */
export type AccountRoute =
  | "/auth/password"
  | "/auth/register/code" | "/auth/register/complete"
  | "/auth/recovery/code" | "/auth/recovery/complete"
  | "/auth/setup/complete"
  | "/auth/account/name" | "/auth/account/reauth"
  | "/auth/account/password/code" | "/auth/account/password"
  | "/auth/account/email/code" | "/auth/account/email"
  | "/auth/admin/accounts" | "/auth/admin/setup-code" | "/auth/admin/unlock" | "/auth/admin/unlock-address";

/** 比服务端等接口的时间（authApi.ts）再长一点：⛔ 不能页面先放弃，那边却做完了 */
const TIMEOUT_MS = 40_000;

/** 没做成。signedOut = 登录已经失效，要去登录页。 */
export class AccountRequestError extends Error {
  constructor(readonly facts: FailureFacts, readonly signedOut = false) {
    super(facts.reason ?? "account request failed");
  }
}

/** 设好密码之后：这台登录上了没有；密码在别处泄露过没有 */
export interface PasswordSetResult {
  signedIn: boolean;
  passwordBreached: boolean;
}

/** @param locale 页面现在用的语言：信用它写 */
export async function postAccount<T = unknown>(route: AccountRoute, fields: Record<string, string>, locale: string): Promise<T> {
  const res = await fetch(route, {
    method: "POST",
    headers: { "content-type": "application/json", "accept-language": locale },
    body: JSON.stringify(fields),
    signal: AbortSignal.timeout(TIMEOUT_MS),
  }).catch(() => null);
  const body = (await res?.json().catch(() => null)) as (FailureFacts & { signedOut?: boolean }) | null | undefined;
  if (res?.ok && body) return body as T;
  if (body?.signedOut) throw new AccountRequestError({}, true);
  // 没连上、超时、回答不成样子、服务出错又说不出原因：都不知道做成了没有
  throw new AccountRequestError(body?.reason ? body : { unanswered: true });
}
