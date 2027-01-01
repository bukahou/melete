import type { components } from "./api.gen";

/**
 * 登录、注册、找回、设定密码、改密码、验证邮箱没做成时：说什么、说在哪一格下面。
 *
 * ⭐ 只看接口给的原因码与数，文字在 messages 的 account.failures / account.problems 里，⛔ 不比对也不显示接口的 message：这里的说法跟着画面走（说在哪一格下面、接着能做什么）。
 * ⭐ 不认识的码（接口以后会加）说通用的一句。
 */
export type FailureReason = components["schemas"]["AuthFailureReason"];
type ProblemKind = components["schemas"]["PasswordProblemKind"];

/** 表单里的一格；值就是那一格输入框的 name。passwordAgain 是新密码再输一次的那格，只在页面上比，⛔ 不交给接口。 */
export type FieldName = "email" | "code" | "password" | "passwordAgain" | "name";

/** 没做成的是哪一步：同一个原因在不同的步骤里说法不同 */
export const ACCOUNT_FLOWS = [
  "signIn", "registerCode", "register", "recoveryCode", "recovery", "recoveryLink", "setup",
  "rename", "reauth", "passwordCode", "changePassword", "emailCode", "changeEmail",
  "createAccount", "issueSetupCode", "unlock", // 管理员的
] as const;
export type AccountFlow = (typeof ACCOUNT_FLOWS)[number];

/** 一句话：messages 里 account 下的键，与要填进去的值 */
export interface Line {
  key: string;
  values?: Record<string, string | number>;
}

export interface Explanation {
  /** 说在哪一格下面；没有 = 说在表单最上面 */
  field?: FieldName;
  lines: Line[];
  /** 说在最上面时，下面再补的一句 */
  detail?: Line;
}

/** 接口的回答里用得到的几样 */
export interface FailureFacts {
  reason?: string;
  retryAfter?: number;
  problems?: { problem: string; limit?: number }[];
  /** 取值见 lib/accountValues.ts */
  reauthMethod?: string;
  /** 没等到回答：⚠️ 事情可能已经做成了 */
  unanswered?: boolean;
}

interface Rule {
  text: string;
  detail?: string;
  field?: FieldName;
}

const GENERIC: Rule = { text: "generic" };
const UNAVAILABLE: Rule = { text: "unavailable" };
const NAME: Rule = { text: "name", field: "name" };

/** 接口会给的全部原因码。契约加了新的，这里不写就编译不过 */
const RULES: Record<FailureReason, Rule> = {
  invalid_credentials: { text: "credentials" },
  throttled: { text: "throttled" }, // 还要等多久另算，见 explainFailure
  account_disabled: { text: "disabled" },
  admission_denied: { text: "registrationClosed" },
  invalid_code: { text: "code", field: "code" },
  username_taken: GENERIC, // 名字可以重复，接口不再给
  email_taken: { text: "emailTaken", field: "email" },
  password_rejected: { text: "generic", field: "password" }, // 逐条说，见 PROBLEMS
  invalid_request: GENERIC,
  invalid_username: GENERIC, // 同上
  invalid_email: { text: "email", field: "email" },
  reauth_required: { text: "reauthRequired" }, // 平时不会显示：页面弹小窗去确认（useReauth）
  flow_expired: GENERIC,
  method_not_allowed: { text: "notAllowed" },
  action_required: { text: "actionRequired", detail: "actionRequiredDetail" },
  second_factor_required: GENERIC,
  challenge_failed: GENERIC,
  user_not_found: GENERIC,
  delivery_unavailable: { text: "mail" },
  delivery_failed: { text: "mail" },
  lookup_unavailable: UNAVAILABLE,
  misconfigured: UNAVAILABLE,
  email_unchangeable: { text: "emailUnchangeable" },
  email_unverified: { text: "emailUnverified" },
};

/** 个别步骤里另有说法 */
const BY_FLOW: Partial<Record<AccountFlow, Partial<Record<FailureReason, Rule>>>> = {
  signIn: { throttled: { text: "throttled", detail: "throttledDetail" } },
  registerCode: { invalid_request: NAME },
  register: { invalid_request: NAME },
  // 分不出是邮箱不对还是设定码不对，所以不说在某一格下面
  setup: { invalid_code: { text: "setupCode", detail: "setupCodeDetail" } },
  rename: { invalid_request: NAME },
  reauth: { invalid_credentials: { text: "password", field: "password" } },
  changeEmail: { email_taken: { text: "emailTakenByOther" } },
  createAccount: {
    email_taken: { text: "emailTakenByOther", field: "email" }, invalid_request: NAME, method_not_allowed: { text: "creationClosed" },
  },
};

/**
 * 「做成了、但回答没收到」之后再交一次，会得到的原因 → 这时该说的话。
 * 这几步用的都是一次性的东西，第二次必然失败，而事情其实已经做成。
 */
const MAYBE_DONE: Partial<Record<AccountFlow, { reasons: FailureReason[]; text: string }>> = {
  register: { reasons: ["invalid_code"], text: "maybeRegistered" },
  recovery: { reasons: ["invalid_code"], text: "maybeSet" },
  recoveryLink: { reasons: ["invalid_code"], text: "maybeSet" },
  setup: { reasons: ["invalid_code"], text: "maybeSet" },
  changePassword: { reasons: ["invalid_code"], text: "maybeSet" },
  changeEmail: { reasons: ["invalid_code"], text: "maybeEmailChanged" },
  createAccount: { reasons: ["email_taken"], text: "maybeCreated" },
};

/** 新密码的每一种问题 → 要不要用到位数 */
const PROBLEMS: Record<ProblemKind, "limit" | null> = {
  too_short: "limit", too_long: "limit", common: null, same_as_identifier: null, invalid_characters: null, same_as_current: null, breached: null,
};

export const isKnownReason = (reason: unknown): reason is FailureReason => typeof reason === "string" && Object.hasOwn(RULES, reason);

/** @param retried 上一次没等到回答，这是再交一次的结果 */
export function explainFailure(facts: FailureFacts, flow: AccountFlow, retried = false): Explanation {
  if (facts.unanswered) return { lines: [{ key: "failures.unanswered" }] };
  if (!isKnownReason(facts.reason)) return { lines: [{ key: "failures.generic" }] };
  const { reason } = facts;
  const maybe = MAYBE_DONE[flow];
  if (retried && maybe?.reasons.includes(reason)) return { lines: [{ key: `failures.${maybe.text}` }] };
  const rule = BY_FLOW[flow]?.[reason] ?? RULES[reason];
  const detail = rule.detail ? { key: `failures.${rule.detail}` } : undefined;
  if (reason === "throttled") {
    const key = flow === "signIn" ? "failures.throttledSignIn" : "failures.throttled";
    return { lines: [{ key, values: waitValues(facts.retryAfter) }], detail };
  }
  if (reason === "password_rejected") return { field: "password", lines: facts.problems?.length ? facts.problems.map(problemLine) : [{ key: "problems.unknown" }] };
  return { field: rule.field, lines: [{ key: `failures.${rule.text}` }], detail };
}

function problemLine({ problem, limit }: { problem: string; limit?: number }): Line {
  if (!Object.hasOwn(PROBLEMS, problem)) return { key: "problems.unknown" };
  if (PROBLEMS[problem as ProblemKind] === null) return { key: `problems.${problem}` };
  return limit === undefined ? { key: "problems.unknown" } : { key: `problems.${problem}`, values: { limit } };
}

/** 还要等多久，都往上取整：不到一分钟说秒，不到一小时说分钟，再长说小时。没说的按「过一会儿」。 */
export function waitValues(seconds: number | undefined): { n: number; unit: "seconds" | "minutes" | "hours" | "unknown" } {
  if (!seconds || seconds < 0) return { n: 0, unit: "unknown" };
  if (seconds < 60) return { n: Math.ceil(seconds), unit: "seconds" };
  const minutes = Math.ceil(seconds / 60);
  return minutes < 60 ? { n: minutes, unit: "minutes" } : { n: Math.ceil(minutes / 60), unit: "hours" };
}

/** 没有脚本的登录：原因在网址里（?error= 与 ?wait=），⛔ 只用来查表，不回显 —— 谁都能构造一个带任意文字的链接。 */
export function failureFromQuery(error: string | undefined, wait: string | undefined): FailureFacts | null {
  if (!error) return null;
  const seconds = /^\d{1,5}$/.test(wait ?? "") ? Number(wait) : undefined;
  return { reason: error, retryAfter: seconds };
}

/**
 * 新密码两次输的不一样：在页面上就拦下，不用问接口。第二格还空着的不算（由「没填」去说）。
 * ⚠️ 前后的空格也是密码的一部分，⛔ 不去掉。
 */
export const passwordsDiffer = (password: string, again: string): boolean => again !== "" && password !== again;
export const PASSWORD_MISMATCH: Explanation = { field: "passwordAgain", lines: [{ key: "failures.passwordMismatch" }] };

/** 邮箱验证码：只留数字。粘贴来的常带空格，日文输入法打出来的是全角 */
export const readEmailCode = (typed: string): string => typed.normalize("NFKC").replace(/\D/g, "");
