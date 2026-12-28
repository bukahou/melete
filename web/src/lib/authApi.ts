/**
 * 替浏览器调 melete-api 的认证接口（登录 / 续期 / 登出）。
 *
 * ⭐ 都要带上访客的地址：接口按来源防刷（连错锁定、限频率），而它看到的上一跳是本服务。
 * 不转交的话，来源那一维对网页上的人不起作用；⛔ 也绝不能拿本服务自己的地址顶替 —— 那等于所有网页用户是同一个来源，会一起被锁住。
 *
 * 原样转交 Cloudflare 写的那一个头：访客自己带来的同名头到不了这里。没有它（本机开发）就不带，接口按「认不出」处理。
 */
export const VISITOR_ADDRESS_HEADER = "cf-connecting-ip";

const API = process.env.MELETE_API_BASE ?? "http://localhost:8899/api/v1";

export function postAuth(path: "/auth/password" | "/auth/refresh" | "/auth/logout", body: unknown, visitor: Headers): Promise<Response> {
  const headers: Record<string, string> = { "content-type": "application/json" };
  const address = visitor.get(VISITOR_ADDRESS_HEADER);
  if (address) headers[VISITOR_ADDRESS_HEADER] = address;
  return fetch(`${API}${path}`, { method: "POST", headers, body: JSON.stringify(body) });
}
