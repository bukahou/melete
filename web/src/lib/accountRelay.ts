import "server-only";
import { NextResponse } from "next/server";
import type { components } from "./api.gen";
import { callAuthApi, type AuthApiRequest } from "./authApi";
import { pickLocale } from "@/i18n/locales";
import { resolveLocale } from "@/i18n/resolve";
import {
  clearAccess, commitSignIn, isExpiringSoon, logAuth, readAccessToken, readDeviceCredential, readRefreshToken, refreshWithApi,
  type TokenPair,
} from "./session";
import { takeTurn } from "./tokenTurns";

/**
 * 浏览器 → 这里 → 接口：账号的各种操作（登录、注册、找回、设定密码、改密码、换邮箱……）。
 *
 * ⭐ 令牌与设备凭据只到这里为止，写进 httpOnly cookie；交给页面的只有「做成了没有」。
 * ⭐ 没做成的只转原因码与数，⛔ 不转 message：它只有中文，页面按原因码说自己的话（lib/accountFailure.ts）。
 * ⛔ 这里不记日志里会带上内容的东西：邮箱、用户名、验证码、链接里的随机串都不记。
 */
export interface ApiAnswer {
  status: number;
  /** null = 没有内容（204），或没等到回答 */
  body: Record<string, unknown> | null;
}

/** 从请求里取要的那几格；别的一概不看，没有的是空串（由接口说哪里不对）。 */
export async function textFields<K extends string>(req: Request, ...names: K[]): Promise<Record<K, string>> {
  const sent = (await req.json().catch(() => null)) as Record<string, unknown> | null;
  return Object.fromEntries(names.map((name) => [name, typeof sent?.[name] === "string" ? sent[name] : ""])) as Record<K, string>;
}

/** 这台设备：给人认的名字，与存着的凭据。 */
export async function thisDevice(visitor: Headers): Promise<{ deviceInfo: string; deviceCredential?: string }> {
  const deviceInfo = visitor.get("user-agent")?.slice(0, 200) ?? "web";
  return { deviceInfo, ...(await deviceCredentialOnly()) };
}

/** 只要凭据、不要名字的接口用。 */
export async function deviceCredentialOnly(): Promise<{ deviceCredential?: string }> {
  const deviceCredential = await readDeviceCredential();
  return deviceCredential ? { deviceCredential } : {};
}

/** 不用登录就能调的。 */
export async function callAsGuest(visitor: Headers, path: string, body: unknown): Promise<ApiAnswer> {
  return ask(path, { body, visitor, locale: await pageLocale(visitor) });
}

/** 登录着才能调的。signedOut = 登录已经失效；renewed = 顺带换了新的令牌，要写进 cookie。 */
export type MemberAnswer = { signedOut: true } | { signedOut: false; answer: ApiAnswer; renewed: TokenPair | null };

/**
 * 用现在的登录调一次。访问令牌快过期、或已经不算数时先续期再调。
 *
 * ⭐ 整件事都在 takeTurn 里：确认本人、换邮箱会当场换掉续期令牌，别的标签页这时来续期要等它做完。
 */
export async function callAsMember(visitor: Headers, path: string, body: unknown, method: AuthApiRequest["method"] = "POST"): Promise<MemberAnswer> {
  const access = await readAccessToken();
  const refresh = await readRefreshToken();
  const locale = await pageLocale(visitor);
  const callWith = (accessToken: string) => ask(path, { method, body, visitor, locale, accessToken });
  if (!refresh) {
    const answer = access ? await callWith(access) : null;
    return answer && answer.status !== 401 ? { signedOut: false, answer, renewed: null } : { signedOut: true };
  }
  return takeTurn(refresh, async (latest, replaced): Promise<MemberAnswer> => {
    let held = latest;
    const renew = async () => {
      const renewal = await refreshWithApi(held?.refreshToken ?? refresh, visitor);
      if (renewal.pair) replaced((held = renewal.pair));
      return renewal;
    };
    let accessToken = held?.accessToken ?? access;
    if (!accessToken || isExpiringSoon(accessToken, Math.floor(Date.now() / 1000))) {
      const renewal = await renew();
      if (!renewal.pair) return renewal.rejected ? { signedOut: true } : { signedOut: false, answer: NO_ANSWER, renewed: held };
      accessToken = renewal.pair.accessToken;
    }
    let answer = await callWith(accessToken);
    // 令牌没到期就不算数了（别处改过密码、换过邮箱）。401 = 什么都没做，续期之后再来一次是安全的
    if (answer.status === 401) {
      const renewal = await renew();
      if (!renewal.pair) return renewal.rejected ? { signedOut: true } : { signedOut: false, answer: NO_ANSWER, renewed: held };
      answer = await callWith(renewal.pair.accessToken);
      if (answer.status === 401) return { signedOut: true };
    }
    const next = sessionIn(answer);
    if (next) replaced((held = next));
    return { signedOut: false, answer, renewed: held };
  });
}

/** 没等到接口的回答。⚠️ 事情可能已经做成了 —— 页面据此换一种说法。 */
const NO_ANSWER: ApiAnswer = { status: 504, body: null };

async function ask(path: string, request: AuthApiRequest): Promise<ApiAnswer> {
  try {
    const res = await callAuthApi(path, request);
    return { status: res.status, body: res.status === 204 ? null : ((await res.json().catch(() => null)) as ApiAnswer["body"]) };
  } catch (e) {
    logAuth("api.no-answer", { path, cause: e instanceof Error ? e.name : "unknown" });
    return NO_ANSWER;
  }
}

/** 回答里这台设备新的登录；没有就是没登录上。 */
export function sessionIn(answer: ApiAnswer): TokenPair | null {
  return answer.status === 200 ? ((answer.body?.session as TokenPair | undefined) ?? null) : null;
}

/** 页面当时用的语言：页面自己说的（请求头）优先 —— 语言可能刚在另一个标签页里换过。 */
async function pageLocale(visitor: Headers): Promise<string> {
  return pickLocale(visitor.get("accept-language")) ?? resolveLocale();
}

// ============ 给页面的回答 ============

const NO_STORE = { "cache-control": "no-store" };

export const succeeded = (body: Record<string, unknown> = {}): NextResponse => NextResponse.json(body, { headers: NO_STORE });

/**
 * 登录已经失效，页面要送去登录页。只清掉那张不算数的访问令牌，好让登录页认得出；
 * ⛔ 续期令牌不在这里清：另一个标签页可能正好换上了新的，由登录页「再看一眼」（见 proxy.ts）。
 */
export function signedOutAnswer(): NextResponse {
  const out = NextResponse.json({ signedOut: true }, { status: 401, headers: NO_STORE });
  clearAccess(out);
  return out;
}

type AuthFailure = components["schemas"]["AuthFailure"];

/** 没做成。没有原因码的（接口出错、没等到回答）照样是一个空的 JSON，页面说通用的那句。 */
export function refused({ status, body }: ApiAnswer): NextResponse {
  const { reason, retryAfter, problems, reauthMethod } = (body ?? {}) as Partial<AuthFailure>;
  return NextResponse.json({ reason, retryAfter, problems, reauthMethod }, { status: status >= 400 ? status : 502, headers: NO_STORE });
}

/** 设好密码之后（注册、找回、设定密码）的回答：登录上了就写 cookie，只告诉页面登录了没有、密码泄露过没有。 */
export function passwordSet(answer: ApiAnswer): NextResponse {
  if (answer.status !== 200) return refused(answer);
  const session = sessionIn(answer);
  const out = succeeded({ signedIn: session !== null, passwordBreached: answer.body?.passwordBreached === true });
  if (session) commitSignIn(out, session);
  return out;
}

/** 登录着的操作的回答：登录失效 → 401；没做成 → 原因码；做成 → answerWith 给的内容。换了新令牌的一并写进 cookie。 */
export function memberAnswer(done: MemberAnswer, answerWith: (body: Record<string, unknown>) => Record<string, unknown> = () => ({})): NextResponse {
  if (done.signedOut) return signedOutAnswer();
  const { answer, renewed } = done;
  const out = answer.status === 200 || answer.status === 204 ? succeeded(answerWith(answer.body ?? {})) : refused(answer);
  if (renewed) commitSignIn(out, renewed);
  return out;
}

