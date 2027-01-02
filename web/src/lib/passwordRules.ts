import type { AccountOptions } from "./accountOptions";

/** 新密码的规则：几位、还不收哪几种。全部由接口给，⛔ 网页这边不另写一份。 */
export type PasswordRules = AccountOptions["password"];

/** 长度之外的规则里网页说得出来的，键与 messages 的 account.rules 相同。 */
const KNOWN = ["common", "same_as_identifier", "breached"] as const;
export type RejectedKind = (typeof KNOWN)[number];

/** 接口列出的、说得出来的几种，按接口给的次序。比网页旧的接口没有这一项，比网页新的会多出没见过的。 */
export const rejectedKinds = ({ rejects }: PasswordRules): RejectedKind[] =>
  (rejects ?? []).filter((kind): kind is RejectedKind => (KNOWN as readonly string[]).includes(kind));

/** 离合格差几位：负数 = 还差，正数 = 多了，0 = 正好在范围里。一个 Unicode 码点算一位，与接口的数法相同。 */
export function lengthGap(password: string, { minLength, maxLength }: PasswordRules): number {
  const length = Array.from(password).length;
  return length < minLength ? length - minLength : Math.max(0, length - maxLength);
}
