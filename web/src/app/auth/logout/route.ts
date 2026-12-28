import { NextResponse } from "next/server";
import { oidc } from "@/lib/auth";
import { postAuth } from "@/lib/authApi";
import { clearSession, logAuth, readRefreshToken } from "@/lib/session";

/** 登出：让 API 吊销该会话（refresh 落库，可撤回），清掉 cookie，回首页（没登录 ⇒ 登录墙送去登录页）。 */
export async function GET(req: Request) {
  const rt = await readRefreshToken();
  if (rt) {
    // 吊销失败不该阻断登出 —— 本地 cookie 清掉，用户体感已登出
    await postAuth("/auth/logout", { refreshToken: rt }, req.headers).catch((e) => console.error("[auth] 吊销会话失败", e));
  }

  const res = NextResponse.redirect(new URL("/", oidc.origin));
  clearSession(res);
  logAuth("logout", { hadRefresh: Boolean(rt) });
  return res;
}
