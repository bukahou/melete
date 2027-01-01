/**
 * 替浏览器调 melete-api 的认证接口（登录、续期、登出、注册、找回、改密码……）。
 *
 * ⭐ 都要带上访客的地址：接口按来源防刷（连错锁定、限频率），而它看到的上一跳是本服务。
 * 不转交的话，来源那一维对网页上的人不起作用；⛔ 也绝不能拿本服务自己的地址顶替 —— 那等于所有网页用户是同一个来源，会一起被锁住。
 *
 * 原样转交 Cloudflare 写的那一个头：访客自己带来的同名头到不了这里。没有它（本机开发）就不带，接口按「认不出」处理。
 */
export const VISITOR_ADDRESS_HEADER = "cf-connecting-ip";

const API = process.env.MELETE_API_BASE ?? "http://localhost:8899/api/v1";

/**
 * 最多等多久，比接口自己的上限（30 秒）长一点：验证码、续期令牌都只能用一次，这边先放弃而接口做完了，再交一次就成了「用过了」。
 */
export const AUTH_API_TIMEOUT_MS = 35_000;

export interface AuthApiRequest {
  method?: "GET" | "POST" | "PATCH";
  body?: unknown;
  /** 访客这次请求的头：只从里面取地址，别的一概不转 */
  visitor: Headers;
  /** 要登录的接口才带 */
  accessToken?: string;
  /** 信用哪种语言写 */
  locale?: string;
}

export function callAuthApi(path: string, { method = "POST", body, visitor, accessToken, locale }: AuthApiRequest): Promise<Response> {
  const headers: Record<string, string> = {};
  if (body !== undefined) headers["content-type"] = "application/json";
  if (accessToken) headers.authorization = `Bearer ${accessToken}`;
  if (locale) headers["accept-language"] = locale;
  const address = visitor.get(VISITOR_ADDRESS_HEADER);
  if (address) headers[VISITOR_ADDRESS_HEADER] = address;
  return fetch(`${API}${path}`, {
    method, headers, cache: "no-store", signal: AbortSignal.timeout(AUTH_API_TIMEOUT_MS),
    ...(body === undefined ? {} : { body: JSON.stringify(body) }),
  });
}

export const postAuth = (path: "/auth/refresh" | "/auth/logout", body: unknown, visitor: Headers): Promise<Response> =>
  callAuthApi(path, { body, visitor });
