import type { components } from "./api.gen";

/**
 * 接口给的、页面要按值判断的几样：怎么确认本人、用什么登录、为什么发不了设定码。
 *
 * ⭐ 契约里它们是普通字符串，另有一份现有取值的清单（ReauthMethod、SignInMethod、SetupCodeBlock）。
 *   这里照清单穷举：契约加了新的，下面不写就编译不过；接口先上线、页面还不认识的，各处走「没见过的」那一支，⛔ 不当成别的哪一种。
 */
export type ReauthMethod = components["schemas"]["ReauthMethod"];
export type SignInMethod = components["schemas"]["SignInMethod"];
type SetupCodeBlock = components["schemas"]["SetupCodeBlock"];

const REAUTH_METHODS: Record<ReauthMethod, true> = { password: true, third_party: true };
const SIGN_IN_METHODS: Record<SignInMethod, true> = { password: true, third_party: true };
const SETUP_CODE_BLOCKS: Record<SetupCodeBlock, true> = { self: true, admin: true, third_party: true, disabled: true, no_email: true, email_unverified: true };

const oneOf = <T extends string>(known: Record<T, true>) => (value: string | undefined): T | null =>
  value !== undefined && Object.hasOwn(known, value) ? (value as T) : null;

/** 要怎么确认是本人；null = 没给，或页面还不会的 */
export const readReauthMethod = oneOf(REAUTH_METHODS);
/** 用什么登录；null = 没记下，或没见过的 */
export const readSignInMethod = oneOf(SIGN_IN_METHODS);
/** 不能发设定码的原因 → messages 的 admin.user.blocked 下的键 */
export const setupCodeBlockKey = (reason: string): SetupCodeBlock | "other" => oneOf(SETUP_CODE_BLOCKS)(reason) ?? "other";
