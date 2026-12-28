/**
 * 信里的找回链接是 /auth/recovery#token=<随机串>。放在 # 后面，浏览器不会把它发给服务器，也不会带进 Referer。
 *
 * 取出来，并立刻从地址栏与这一条历史记录里去掉：拿到它的人能换掉密码。⛔ 只留在页面的内存里。
 * @returns 没有就是 null
 */
export function takeRecoveryToken(): string | null {
  const token = new URLSearchParams(window.location.hash.slice(1)).get("token");
  if (token === null) return null;
  window.history.replaceState(window.history.state, "", window.location.pathname + window.location.search);
  return token || null;
}
