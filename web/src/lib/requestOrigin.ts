/**
 * 挡住别的网站替访客提交。
 *
 * 会话 cookie 是 SameSite=Lax，别的网站提交不了「已经登录的人」的操作；但登录、注册、找回这些本来就不带会话，
 * 别的网站做一个表单，就能让访客不知不觉登进它指定的账号，之后的学习记录都记在那个账号上。
 *
 * 判法是通行的那一套（Go 标准库的 CrossOriginProtection 也这样）：
 *   1. 只管会改变状态的方法 —— ⇒ GET 路由 ⛔ 不做改变状态的事（登出是例外，它用下面的 isForeignVisit）；
 *   2. 有 Sec-Fetch-Site 就看它：浏览器自己填的，页面上的脚本改不了。同一个上级域名下的别的应用是 same-site，也不收；
 *   3. 没有它（旧浏览器、http 的局域网地址）就比 Origin；
 *   4. 两个都没有 = 不是浏览器发的（脚本、探针），它们手里没有访客的 cookie，放行。
 */
const SAFE_METHODS = new Set(["GET", "HEAD", "OPTIONS"]);

/** @param siteOrigin 本站的源，取自配置，⛔ 不取自请求的 Host */
export function isForeignWrite(method: string, headers: Headers, siteOrigin: string): boolean {
  if (SAFE_METHODS.has(method.toUpperCase())) return false;
  const site = headers.get("sec-fetch-site");
  if (site !== null) return site !== "same-origin" && site !== "none";
  const origin = headers.get("origin");
  return origin !== null && origin !== new URL(siteOrigin).origin;
}

/**
 * 这次打开网页是不是别的网站领来的（点了那边的链接、被那边跳转过来，中间经过本站的跳转也算）。
 * 地址栏手输的、书签不算。没有 Sec-Fetch-Site 的旧浏览器看 Referer；它也没有时当作手输的。
 */
export function isForeignVisit(headers: Headers, siteOrigin: string): boolean {
  const site = headers.get("sec-fetch-site");
  if (site !== null) return site !== "same-origin" && site !== "none";
  const referer = headers.get("referer");
  if (referer === null) return false;
  return !URL.canParse(referer) || new URL(referer).origin !== new URL(siteOrigin).origin;
}
