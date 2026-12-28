import { NextResponse } from "next/server";
import { oidc } from "@/lib/auth";
import { clearSession, logAuth, readRefreshToken } from "@/lib/session";

const API = process.env.MELETE_API_BASE ?? "http://localhost:8899/api/v1";

/** 登出：让 API 吊销该会话（refresh 落库，可撤回），清掉 cookie，回首页（没登录 ⇒ 登录墙送去登录页）。 */
export async function GET() {
  const rt = await readRefreshToken();
  if (rt) {
    // 吊销失败不该阻断登出 —— 本地 cookie 清掉，用户体感已登出
    await fetch(`${API}/auth/logout`, {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify({ refreshToken: rt }),
    }).catch((e) => console.error("[auth] 吊销会话失败", e));
  }

  const res = NextResponse.redirect(new URL("/", oidc.origin));
  clearSession(res);
  logAuth("logout", { hadRefresh: Boolean(rt) });
  return res;
}
