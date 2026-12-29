import { cookies } from "next/headers";
import { oidc } from "./auth";
import { postAuth } from "./authApi";
import { TRIP_TTL_S } from "./signInTrip";
import { takeOnlyTurn, takeTurn } from "./tokenTurns";
import {
  ACCESS_COOKIE,
  REFRESH_COOKIE,
  RENEW_MARK_COOKIE,
  RENEW_MARK_TTL_S,
  type TokenPair,
} from "./session-core";

export * from "./session-core";

/**
 * 会话生命周期的【门面】—— cookie 的读、写、清、刷新，全部只经这里。
 *
 * 纯逻辑（过期判定、proxy 决策、return 校验）在 session-core.ts；
 * 这里是绑定 Next 运行时的副作用层。proxy.ts / api.ts / 各 route ⛔ 不再自己
 * `cookies.set` —— 2026-09-08 之前它们各写各的，于是 cookie 寿命（auth.ts）
 * 和刷新时机（proxy.ts）脱节了 5 分钟，谁也没发现。改一处 = 改全部，是这个门面的意义。
 */

/** NextResponse 与 Route Handler 的 response 都满足这个最小接口。 */
export interface CookieWriter {
  cookies: {
    set: (name: string, value: string, opts: Record<string, unknown>) => void;
    delete: (name: string) => void;
  };
}

function cookieBase() {
  return { httpOnly: true, sameSite: "lax" as const, secure: oidc.origin.startsWith("https"), path: "/" };
}

/**
 * 写入一对新 token。
 *
 * ⭐ access 的 maxAge **严格等于** expiresIn，⛔ 不再 +300。
 *   旧注释说「让 cookie 比 token 多活一点，由 proxy 触发刷新」—— 意图是对的，
 *   但 proxy 当时只看 cookie 在不在、从不在 cookie 存在时刷新，于是那 5 分钟
 *   变成「信封在、信作废、每次访问 500」。现在 proxy 直接读 token 的 exp（core），
 *   不再需要靠 cookie 寿命来「感知」过期，maxAge 只是第二道保险。
 */
export function commitSession(res: CookieWriter, pair: TokenPair): void {
  const base = cookieBase();
  res.cookies.set(ACCESS_COOKIE, pair.accessToken, { ...base, maxAge: pair.expiresIn });
  res.cookies.set(REFRESH_COOKIE, pair.refreshToken, { ...base, maxAge: 30 * 24 * 3600 });
}

/**
 * 人刚刚亲自登录好、确认过本人、或换好邮箱：写下新的一对，连同设备凭据。
 * 「刚 renew 过」的标记一并去掉：它说的是之前那个登录，留着的话，下一次 401 会直接把刚换好的登出。
 */
export function commitSignIn(res: CookieWriter, pair: TokenPair): void {
  commitSession(res, pair);
  commitDevice(res, pair.device);
  res.cookies.delete(RENEW_MARK_COOKIE);
}

/** 登出：两个都清。⛔ 不清设备凭据（见 commitDevice）。 */
export function clearSession(res: CookieWriter): void {
  res.cookies.delete(ACCESS_COOKIE);
  res.cookies.delete(REFRESH_COOKIE);
  res.cookies.delete(RENEW_MARK_COOKIE);
}

/** 只清 access（/auth/renew 用）：留着 refresh，让 proxy 在下一跳换新。 */
export function clearAccess(res: CookieWriter): void {
  res.cookies.delete(ACCESS_COOKIE);
}

/** 打上「刚 renew 过」标记，30s 内再撞 401 就升级为登出（防死循环，见 core）。 */
export function markRenewed(res: CookieWriter): void {
  res.cookies.set(RENEW_MARK_COOKIE, "1", { ...cookieBase(), maxAge: RENEW_MARK_TTL_S });
}

/**
 * 「登录过的设备」的凭据。有了它，别人拿这个用户名连着输错，锁不住本人登录过的浏览器。它不能代替密码。
 *
 * - 内容由 API 给，本层只管存取：下次密码登录原样带上，API 给了新的就盖掉原来的，没给就不动；
 * - ⛔ 登出时不清：清了，下次登录又成了新设备；
 * - ⛔ 与密码同级：不写日志、不放进网址。
 *
 * 线上的名字带 `__Host-` 前缀：浏览器只收本域名自己经 https 设的，别的子域名盖不掉它。
 * 本机用 http 开发时浏览器不收这种，另用一个不带前缀的名字。
 */
export function deviceCookieName(): string {
  return cookieBase().secure ? "__Host-melete_device" : "melete_device";
}

export function commitDevice(res: CookieWriter, device: TokenPair["device"]): void {
  if (!device) return;
  res.cookies.set(deviceCookieName(), device.credential, { ...cookieBase(), maxAge: device.expiresIn });
}

export async function readDeviceCredential(): Promise<string | null> {
  return (await cookies()).get(deviceCookieName())?.value ?? null;
}

/**
 * 出发去第三方登录的几趟（signInTrip.ts）。名字的规矩同设备凭据：线上带 `__Host-`，别的子域名塞不进来 ——
 * 塞得进来的话，回来时的核对就没有意义了。
 */
function tripCookieName(): string {
  return cookieBase().secure ? "__Host-melete_trip" : "melete_trip";
}

export async function readTripCookie(): Promise<string | null> {
  return (await cookies()).get(tripCookieName())?.value ?? null;
}

/** null = 一趟都没有了，清掉。 */
export function commitTripCookie(res: CookieWriter, trips: string | null): void {
  if (trips === null) {
    // __Host- 的 cookie 清掉时也要带 Secure 与 Path=/，不然浏览器不理
    res.cookies.set(tripCookieName(), "", { ...cookieBase(), maxAge: 0 });
    return;
  }
  res.cookies.set(tripCookieName(), trips, { ...cookieBase(), maxAge: TRIP_TTL_S });
}

/** 当前请求的 access token；没有则未登录。 */
export async function readAccessToken(): Promise<string | null> {
  return (await cookies()).get(ACCESS_COOKIE)?.value ?? null;
}

export async function readRefreshToken(): Promise<string | null> {
  return (await cookies()).get(REFRESH_COOKIE)?.value ?? null;
}

export async function hasRenewMark(): Promise<boolean> {
  return Boolean((await cookies()).get(RENEW_MARK_COOKIE)?.value);
}

/** 续期的结果。没续上时 rejected 说得出是哪一种：true = 接口说这张不算数了；false = 没问成（断线、接口出错），⛔ 不能当成登录失效。 */
export type Renewal = { pair: TokenPair } | { pair: null; rejected: boolean };

/**
 * 拿 refresh 去 API 换一对新的。visitor 是访客这次请求的头。
 *
 * ⛔ 只在 takeTurn 里调：旧的那张过了接口给的一分钟再来，会被当成重放、吊销这个人的全部会话；为什么要排队见 tokenTurns.ts。
 */
export async function refreshWithApi(refreshToken: string, visitor: Headers): Promise<Renewal> {
  const res = await postAuth("/auth/refresh", { refreshToken }, visitor).catch(() => null);
  if (!res?.ok) return { pair: null, rejected: res?.status === 401 };
  return { pair: (await res.json()) as TokenPair };
}

/** 给这个登录续期；别的标签页刚续过的，直接拿它换好的那一对。 */
export function renewSession(refreshToken: string, visitor: Headers): Promise<Renewal> {
  return takeTurn(refreshToken, renewWith(refreshToken, visitor));
}

/** 拿登录回来的一次性票据换第一对令牌。与续期是同一个接口，只是票据用过就不再认（见 takeOnlyTurn）。 */
export function redeemTicket(ticket: string, visitor: Headers): Promise<Renewal> {
  return takeOnlyTurn(ticket, renewWith(ticket, visitor));
}

function renewWith(refreshToken: string, visitor: Headers) {
  return async (latest: TokenPair | null, replaced: (next: TokenPair) => void): Promise<Renewal> => {
    if (latest) return { pair: latest };
    const renewal = await refreshWithApi(refreshToken, visitor);
    if (renewal.pair) replaced(renewal.pair);
    return renewal;
  };
}

/**
 * 这个浏览器换上了新的登录 next：原来的那条没有人再用了，结束它。
 * 还是同一个账号时，别的标签页拿着旧的来，直接换给它新的（见 tokenTurns）。结束不了只留痕，不影响新的登录。
 */
export async function replaceSession(oldRefresh: string, next: TokenPair, sameAccount: boolean, visitor: Headers): Promise<void> {
  await takeTurn(oldRefresh, async (latest, replaced) => {
    await postAuth("/auth/logout", { refreshToken: latest?.refreshToken ?? oldRefresh }, visitor)
      .catch((e) => logAuth("session.replace-failed", { cause: e instanceof Error ? e.name : "unknown" }));
    if (sameAccount) replaced(next);
  });
}

/**
 * 认证路径的结构化日志（一行 JSON，进 Pod 日志）。
 *
 * ⛔ 永远不记 token 本身，只记事件与原因。
 * 存在的理由：2026-09-08 那次故障，用户看到的只是 digest 2012285127，
 * 是靠翻 Pod 日志才对上「GET /banks → 401」—— 这一层此前对自己的决策一言不发。
 * 以后 refresh 成/败、renew 触发、循环熔断，都自己会说话。
 */
export function logAuth(evt: string, fields: Record<string, string | number | boolean | null> = {}): void {
  console.log(JSON.stringify({ ts: new Date().toISOString(), src: "web.auth", evt, ...fields }));
}
