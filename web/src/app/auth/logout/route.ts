import { NextResponse } from "next/server";
import { oidc } from "@/lib/auth";
import { postAuth } from "@/lib/authApi";
import { isForeignVisit } from "@/lib/requestOrigin";
import { clearSession, logAuth, readRefreshToken } from "@/lib/session";

/**
 * 登出：让 API 吊销该会话（refresh 落库，可撤回），清掉 cookie，回首页（没登录 ⇒ 登录墙送去登录页）。
 * 别的网站领来的不登出，直接回首页。
 */
export async function GET(req: Request) {
  if (isForeignVisit(req.headers, oidc.origin)) {
    logAuth("logout.foreign");
    return goHomeByOurselves();
  }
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

/**
 * ⭐ 用一张自己的页面去首页，⛔ 不用 302：跳转会接着算在「别的网站领来的」头上。这个登录要是已经不算数了，
 * api.ts 会把人送来这里登出（它的熔断），一直算在别人头上就一直登不出，来回跳个不停。
 */
function goHomeByOurselves(): NextResponse {
  return new NextResponse('<!doctype html><meta charset="utf-8"><title>Melete</title><meta http-equiv="refresh" content="0;url=/"><a href="/">Melete</a>', {
    headers: { "content-type": "text/html; charset=utf-8", "cache-control": "no-store" },
  });
}
