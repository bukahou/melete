import { NextResponse } from "next/server";
import { oidc, passwordLogin } from "@/lib/auth";
import { postAuth } from "@/lib/authApi";
import { waitMinutes, type PasswordLoginError } from "@/lib/passwordLoginError";
import { commitDevice, commitSession, logAuth, readDeviceCredential, safeReturnPath, type TokenPair } from "@/lib/session";

/**
 * 调试账号的密码登录：转发给 API 换 token，再把 token 落进 httpOnly cookie。
 * 表单在 /auth/login/password —— 一个不在任何地方链接的页面；开关关着时本路由与那一页都是 404。
 * ⭐ 能不能登进去由 API 自己的开关决定：本层开着而 API 没开，同样 404。
 */
export async function POST(req: Request) {
  if (!passwordLogin.enabled) return new NextResponse(null, { status: 404 });

  const form = await req.formData();
  const username = String(form.get("username") ?? "");
  const password = String(form.get("password") ?? "");
  const returnTo = safeReturnPath(String(form.get("return") ?? ""));

  // 错误只回一个代码（被限时另带还要等几分钟），文案由页面查表 —— ⛔ 不把任何来自 API 的文字带进 URL
  const back = (error: PasswordLoginError, wait: number | null = null) => {
    const url = new URL("/auth/login/password", oidc.origin);
    url.searchParams.set("return", returnTo);
    url.searchParams.set("error", error);
    if (wait !== null) url.searchParams.set("wait", String(wait));
    // 303：把 POST 变 GET，避免刷新时重复提交
    return NextResponse.redirect(url, 303);
  };

  if (!username || !password) return back("credentials");

  const res = await postAuth(
    "/auth/password",
    {
      username,
      password,
      deviceInfo: req.headers.get("user-agent")?.slice(0, 200) ?? "web",
      deviceCredential: (await readDeviceCredential()) ?? undefined,
    },
    req.headers,
  );
  switch (res.status) {
    case 404: // API 自己的开关没开 —— 与本层没开一样是 404
      return new NextResponse(null, { status: 404 });
    case 401: // 用户名不存在与密码不对是同一个回答，⛔ 不细分
      return back("credentials");
    case 403:
      return back("disabled");
    case 429: // 错得太多被锁住，或登录得太频繁：密码对了也进不来，要等
      return back("rate", waitMinutes(((await res.json().catch(() => null)) as { retryAfter?: unknown } | null)?.retryAfter));
  }
  if (!res.ok) {
    console.error("[auth] API 密码登录失败", res.status, await res.text());
    return new NextResponse("认证服务不可用", { status: 502 });
  }

  const pair = (await res.json()) as TokenPair;
  const out = NextResponse.redirect(new URL(returnTo, oidc.origin), 303);
  commitSession(out, pair);
  commitDevice(out, pair);
  logAuth("login.password", {});
  return out;
}
