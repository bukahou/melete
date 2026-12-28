/**
 * web 端的认证 —— **token 由 melete-api 签发，本层只负责持有与转发**。
 *
 * 为什么由 API 签发：
 * iOS 端的加入让 API 必须成为 token 的唯一签发方，web 与 iOS 从此是平等客户端。
 * 原先 web 自己验 id_token、自己签会话 JWT 的做法已废止 ——
 * 那套逻辑无法被原生 App 复用，且导致 API 只能「相信 web 说的账号是谁」。
 *
 * 存储位置按平台取最佳实践（token 本身两端相同）：
 *   web  → httpOnly cookie：SSR 要在服务端读到它做登录墙，且 XSS 偷不走
 *   iOS  → Keychain
 *
 * ⭐ 本文件只有认证配置。cookie 的读、写、清、刷新、过期判定全部在 lib/session.ts（门面）+ lib/session-core.ts（纯逻辑），
 *   ⛔ 不要往这里加 cookie 相关的东西。
 * ⭐ 用户名 + 密码的账号开不开，网页这边没有开关：以接口的 GET /auth/options 为准（lib/accountOptions.ts）。
 */

function required(name: string): string {
  const v = process.env[name];
  if (!v) throw new Error(`缺少环境变量 ${name}（凭证类无默认值是有意为之）`);
  return v;
}

/**
 * 第三方登录由 melete-api 代理：web 不持有 client_secret、不自己走 PKCE，也不知道上游是谁。
 * 登录 = 302 到 api 的 /auth/oidc/start；回来时 api 把一张一次性票据（refresh token）
 * 交给 web 服务端，web 拿它去 /auth/refresh 换正式的一对并写 cookie。
 * 这样在上游只登记一个 client（api），web 与 iOS 天然同一账号。
 */
export const oidc = {
  get origin() { return required("MELETE_WEB_ORIGIN"); },
  /** api 的**公网**地址 —— 浏览器要被 302 到这里，不能用集群内的 ClusterIP */
  get apiPublicBase() { return required("MELETE_API_PUBLIC_BASE"); },
};
